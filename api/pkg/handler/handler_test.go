package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/effprime/blog/pkg/database"
)

func TestValidatePostRequiresContents(t *testing.T) {
	err := validatePost(database.Post{Contents: " \n\t ", Author: "Ada"})
	if err == nil {
		t.Fatal("validatePost accepted blank contents")
	}
}

func TestDecodeJSONRejectsTrailingInvalidData(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/posts", strings.NewReader(`{"contents":"Post body","author":"Ada"} invalid`))
	response := httptest.NewRecorder()
	var post database.Post

	err := decodeJSON(response, request, &post)
	if err == nil {
		t.Fatal("decodeJSON accepted trailing invalid data")
	}
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}
