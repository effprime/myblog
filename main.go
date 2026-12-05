package main

import (
	"log"
	"net/http"
	"os"
	"time"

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

	db, err := database.NewSQLDatabase(&database.PostgresSettings{
		DSN:     dsn,
		Table:   table,
		Timeout: 10 * time.Second,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer db.Cleanup()

	api := handler.New(db)
	log.Printf("blog API listening on %s", address)
	if err := http.ListenAndServe(address, api); err != nil {
		log.Fatal(err)
	}
}
