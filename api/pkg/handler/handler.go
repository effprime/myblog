package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/effprime/blog/pkg/database"
)

type Handler struct {
	db   database.Database
	auth Authenticator
}

func New(db database.Database) *Handler {
	return &Handler{db: db}
}

func NewWithAuth(db database.Database, authenticator Authenticator) *Handler {
	return &Handler{db: db, auth: authenticator}
}

func NewHandler(db database.Database) *Handler {
	return New(db)
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /posts", h.GetPosts)
	mux.HandleFunc("GET /posts/{id}", h.GetPost)
	mux.HandleFunc("GET /categories", h.GetCategories)

	createPost := http.HandlerFunc(h.CreatePost)
	updatePost := http.HandlerFunc(h.UpdatePost)
	deletePost := http.HandlerFunc(h.DeletePost)
	if h.auth != nil {
		createPost = h.requirePermission("post:write", createPost)
		updatePost = h.requirePermission("post:write", updatePost)
		deletePost = h.requirePermission("post:delete", deletePost)
	}

	mux.Handle("POST /posts", createPost)
	mux.Handle("PATCH /posts/{id}", updatePost)
	mux.Handle("PUT /posts/{id}", updatePost)
	mux.Handle("DELETE /posts/{id}", deletePost)
	return mux
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.Routes().ServeHTTP(w, r)
}

func (h *Handler) requirePermission(permission string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity, err := h.auth.Authenticate(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !identity.HasPermission(permission) {
			writeError(w, http.StatusForbidden, "insufficient permissions")
			return
		}

		ctx := WithIdentity(r.Context(), identity)
		next(w, r.WithContext(ctx))
	}
}

func (h *Handler) GetPost(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing post id")
		return
	}

	post, err := h.db.GetPost(r.Context(), id)
	if err != nil {
		h.writeDatabaseError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, post)
}

func (h *Handler) GetPosts(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := &database.PostFilter{
		Author:   query.Get("author"),
		Category: query.Get("category"),
		Contents: firstQueryValue(query, "contents", "q"),
	}

	createdAt, err := parseTimeRange(query, "created_at_start", "created_at_end")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updatedAt, err := parseTimeRange(query, "updated_at_start", "updated_at_end")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	filter.CreatedAt = createdAt
	filter.UpdatedAt = updatedAt

	limit, err := parseUintQuery(query.Get("limit"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid limit")
		return
	}
	offset, err := parseUintQuery(query.Get("offset"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid offset")
		return
	}
	if limit > 0 || offset > 0 {
		filter.Pagination = &database.PaginationFilter{Limit: limit, Offset: offset}
	}

	posts, err := h.db.GetPosts(r.Context(), filter)
	if err != nil {
		h.writeDatabaseError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, posts)
}

func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) {
	var post database.Post
	if err := decodeJSON(w, r, &post); err != nil {
		return
	}
	if err := validatePost(post); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.db.SavePost(r.Context(), &post); err != nil {
		h.writeDatabaseError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, post)
}

func (h *Handler) UpdatePost(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing post id")
		return
	}

	var post database.Post
	if err := decodeJSON(w, r, &post); err != nil {
		return
	}
	if err := validatePost(post); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.db.UpdatePost(r.Context(), id, &post); err != nil {
		h.writeDatabaseError(w, err)
		return
	}

	updated, err := h.db.GetPost(r.Context(), id)
	if err != nil {
		h.writeDatabaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeletePost(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing post id")
		return
	}

	if err := h.db.DeletePost(r.Context(), id); err != nil {
		h.writeDatabaseError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.db.GetCategories(r.Context())
	if err != nil {
		h.writeDatabaseError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, categories)
}

func (h *Handler) writeDatabaseError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, database.ErrPostNotFound):
		writeAPIError(w, http.StatusNotFound, "post_not_found", "post not found")
	case errors.Is(err, database.ErrPostConflict):
		writeAPIError(w, http.StatusConflict, "post_conflict", "post conflicts with existing data")
	case errors.Is(err, database.ErrDatabaseUnavailable):
		writeAPIError(w, http.StatusServiceUnavailable, "database_unavailable", "database unavailable")
	default:
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return err
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}

func validatePost(post database.Post) error {
	if strings.TrimSpace(post.Contents) == "" {
		return errors.New("contents is required")
	}
	if strings.TrimSpace(post.Author) == "" {
		return errors.New("author is required")
	}
	category := strings.TrimSpace(post.Category)
	if category == "" {
		return errors.New("category is required")
	}
	if category != post.Category || !categorySlugPattern.MatchString(category) {
		return errors.New("category must be a lowercase slug containing letters, numbers, and hyphens")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		return
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeAPIError(w, status, httpStatusCode(status), message)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func httpStatusCode(status int) string {
	return strings.ToLower(strings.ReplaceAll(http.StatusText(status), " ", "_"))
}

func parseUintQuery(value string) (uint64, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, err
	}
	return parsed, nil
}

func parseTimeRange(queryValues interface{ Get(string) string }, startKey, endKey string) (*database.TimeRange, error) {
	startValue := queryValues.Get(startKey)
	endValue := queryValues.Get(endKey)
	if startValue == "" && endValue == "" {
		return nil, nil
	}

	result := &database.TimeRange{}
	if startValue != "" {
		start, err := time.Parse(time.RFC3339, startValue)
		if err != nil {
			return nil, errors.New("invalid " + startKey)
		}
		result.Start = start
	}
	if endValue != "" {
		end, err := time.Parse(time.RFC3339, endValue)
		if err != nil {
			return nil, errors.New("invalid " + endKey)
		}
		result.End = end
	}
	return result, nil
}

func firstQueryValue(query interface{ Get(string) string }, keys ...string) string {
	for _, key := range keys {
		if value := query.Get(key); value != "" {
			return value
		}
	}
	return ""
}

var categorySlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
