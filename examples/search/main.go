// Command search demonstrates finding notes with the Trilium client.
//
// Usage:
//
//	export TRILIUM_URL=http://localhost:8080
//	export TRILIUM_TOKEN=your-etapi-token
//	go run ./examples/search "note.title *=* demo"
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	trilium "github.com/RaynLight/go-trilliumnotesapi"
)

func main() {
	baseURL := getenv("TRILIUM_URL", "http://localhost:8080")
	token := os.Getenv("TRILIUM_TOKEN")
	if token == "" {
		log.Fatal("set TRILIUM_TOKEN to your ETAPI token")
	}
	query := "note.type = text"
	if len(os.Args) > 1 {
		query = os.Args[1]
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := trilium.Connect(ctx, baseURL, token)
	if err != nil {
		log.Fatalf("connect: %v", err)
	}

	notes, err := client.FindNotes(ctx, query, trilium.SearchOptions{Limit: 25})
	if err != nil {
		log.Fatalf("search: %v", err)
	}

	fmt.Printf("found %d note(s) for %q:\n", len(notes), query)
	for _, n := range notes {
		fmt.Printf("  %-14s %s\n", n.NoteID, n.Title)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
