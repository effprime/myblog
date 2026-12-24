package main

import (
	"log"
	"net/http"
	"os"
	"time"

	blogauth "github.com/effprime/blog/pkg/auth"
	"github.com/effprime/blog/pkg/database"
	"github.com/effprime/blog/pkg/handler"
)

func main() {
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		log.Fatal("DATABASE_DSN is required")
	}

	table := os.Getenv("DATABASE_TABLE")
	if table == "" {
		table = "posts"
	}

	address := os.Getenv("HTTP_ADDRESS")
	if address == "" {
		address = ":8080"
	}

	auth0Domain := os.Getenv("AUTH0_DOMAIN")
	auth0Audience := os.Getenv("AUTH0_AUDIENCE")
	if auth0Domain == "" || auth0Audience == "" {
		log.Fatal("AUTH0_DOMAIN and AUTH0_AUDIENCE are required")
	}

	db, err := database.NewSQLDatabase(&database.PostgresSettings{
		DSN:     dsn,
		Table:   table,
		Timeout: 10 * time.Second,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer db.Cleanup()

	authenticator, err := blogauth.NewAuth0(blogauth.Auth0Config{
		Domain:   auth0Domain,
		Audience: auth0Audience,
	})
	if err != nil {
		log.Fatal(err)
	}

	api := handler.NewWithAuth(db, authenticator)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("/", api)

	log.Printf("blog API listening on %s", address)
	if err := http.ListenAndServe(address, mux); err != nil {
		log.Fatal(err)
	}
}
