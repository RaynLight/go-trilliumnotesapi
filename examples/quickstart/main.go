// Command quickstart demonstrates connecting to a Trilium server, ensuring a
// folder structure exists, and creating a note containing Markdown, a code
// block and an embedded image.
//
// Usage:
//
//	export TRILIUM_URL=http://localhost:8080
//	export TRILIUM_TOKEN=your-etapi-token
//	go run ./examples/quickstart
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

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Connect verifies the server and token via /app-info.
	client, err := trilium.Connect(ctx, baseURL, token)
	if err != nil {
		log.Fatalf("connect: %v", err)
	}

	// Idempotently ensure a folder path exists.
	folder, err := client.EnsureFolder(ctx, "Programmatic/2026/Demo")
	if err != nil {
		log.Fatalf("ensure folder: %v", err)
	}
	fmt.Println("folder:", folder.NoteID)

	// Build a rich note with Markdown, a code block and an image.
	body := []trilium.Content{
		trilium.Markdown("# Demo note\n\nCreated by **go-trilliumnotesapi**.\n\n- one\n- two"),
		trilium.Code("go", "package main\n\nfunc main() { println(\"hello\") }"),
	}
	if path := os.Getenv("TRILIUM_IMAGE"); path != "" {
		body = append(body, trilium.ImageFile(path))
	}

	note, err := client.CreateNote(ctx, folder.NoteID, "Quickstart demo", body...)
	if err != nil {
		log.Fatalf("create note: %v", err)
	}
	fmt.Println("created note:", note.NoteID)

	// A Mermaid diagram note lives alongside it in the same folder.
	diagram, err := client.CreateMermaidNote(ctx, folder.NoteID, "Quickstart flow", `graph TD;
  A[Connect] --> B[EnsureFolder];
  B --> C[CreateNote];
  C --> D[Done];`)
	if err != nil {
		log.Fatalf("create mermaid note: %v", err)
	}
	fmt.Println("created mermaid note:", diagram.NoteID)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
