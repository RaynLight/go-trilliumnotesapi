package trilium_test

// Live integration tests against a real Trilium server.
//
// These are SKIPPED automatically unless TRILIUM_TOKEN is set, so they never run
// in CI or during a plain `go test ./...`. To run them against your own server:
//
//	source .env   # exports TRILIUM_URL and TRILIUM_TOKEN (gitignored)
//	go test -run TestLive -v ./...
//
// Everything is created under a single, timestamped sandbox folder named
// "go-trilliumnotesapi tests <RFC3339>" so each run is easy to find in the
// Trilium tree and the runs do not collide. The tests intentionally do NOT
// delete what they create, so you can open the notes in the UI and verify them.
//
// This file is written as a black-box test (package trilium_test) so it uses
// only the public API — it also serves as a worked example of the whole library.

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	trilium "github.com/RaynLight/go-trilliumnotesapi"
)

// liveFixture holds the shared client and sandbox root for the subtests.
type liveFixture struct {
	client *trilium.Client
	root   trilium.Folder
}

// setupLive connects to the configured server and creates a fresh sandbox
// folder, skipping the whole test when no token is configured.
func setupLive(t *testing.T) *liveFixture {
	t.Helper()
	token := os.Getenv("TRILIUM_TOKEN")
	if token == "" {
		t.Skip("set TRILIUM_TOKEN (e.g. `source .env`) to run live integration tests")
	}
	baseURL := os.Getenv("TRILIUM_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client, err := trilium.Connect(ctx, baseURL, token)
	if err != nil {
		t.Fatalf("connect to %s: %v", baseURL, err)
	}
	info, _ := client.Ping(ctx)
	if info != nil {
		t.Logf("connected to Trilium %s (db %d, node %s)", info.AppVersion, info.DBVersion, info.NodeVersion)
	}

	name := "go-trilliumnotesapi tests " + time.Now().Format(time.RFC3339)
	root, err := client.EnsureFolder(ctx, name)
	if err != nil {
		t.Fatalf("create sandbox folder: %v", err)
	}
	t.Logf("sandbox folder %q -> noteId %s", name, root.NoteID)
	return &liveFixture{client: client, root: root}
}

func TestLive(t *testing.T) {
	fx := setupLive(t)
	c := fx.client
	root := fx.root
	ctx := context.Background()

	// 1) Folders: nested paths, created once and reused on repeat (idempotent).
	t.Run("Folders", func(t *testing.T) {
		q2, err := root.EnsurePath(ctx, "Projects/2026/Q2")
		if err != nil {
			t.Fatalf("EnsurePath: %v", err)
		}
		again, err := root.EnsurePath(ctx, "Projects/2026/Q2")
		if err != nil {
			t.Fatalf("EnsurePath (repeat): %v", err)
		}
		if again.NoteID != q2.NoteID {
			t.Errorf("EnsurePath not idempotent: %s != %s", again.NoteID, q2.NoteID)
		}
		t.Logf("nested folder Projects/2026/Q2 -> %s", q2.NoteID)
	})

	// 2) Markdown: rendered to HTML (headings, lists, tables, emphasis, links).
	t.Run("Markdown", func(t *testing.T) {
		md := "# Release notes\n\n" +
			"**Bold**, _italic_, and a [link](https://example.com).\n\n" +
			"- first\n- second\n\n" +
			"| Feature | Status |\n|---------|--------|\n| Notes   | done   |\n"
		note, err := c.CreateMarkdownNote(ctx, root.NoteID, "Markdown demo", md)
		if err != nil {
			t.Fatalf("CreateMarkdownNote: %v", err)
		}
		got, _, err := c.Notes.GetContent(ctx, note.NoteID)
		if err != nil {
			t.Fatalf("GetContent: %v", err)
		}
		for _, want := range []string{"<h1>Release notes</h1>", "<strong>Bold</strong>", "<table>", "<li>first</li>"} {
			if !strings.Contains(got, want) {
				t.Errorf("rendered markdown missing %q in: %s", want, got)
			}
		}
		t.Logf("markdown note -> %s", note.NoteID)
	})

	// 3) Code block inside a text note (rendered HTML <pre><code class=...>).
	t.Run("CodeBlockInText", func(t *testing.T) {
		note, err := c.CreateNote(ctx, root.NoteID, "Code-in-text demo",
			trilium.Markdown("Here is some Go:"),
			trilium.Code("go", "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}"),
		)
		if err != nil {
			t.Fatalf("CreateNote: %v", err)
		}
		got, _, _ := c.Notes.GetContent(ctx, note.NoteID)
		if !strings.Contains(got, `<pre><code class="language-go">`) {
			t.Errorf("missing code block markup in: %s", got)
		}
		t.Logf("code-in-text note -> %s", note.NoteID)
	})

	// 4) Standalone code note (type=code with a real MIME type).
	t.Run("CodeNote", func(t *testing.T) {
		src := "package main\n\nfunc main() {}\n"
		note, err := c.CreateCodeNote(ctx, root.NoteID, "main.go", "text/x-go", src)
		if err != nil {
			t.Fatalf("CreateCodeNote: %v", err)
		}
		full, _, err := c.Notes.Get(ctx, note.NoteID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if full.Type != trilium.NoteTypeCode {
			t.Errorf("note type = %q, want code", full.Type)
		}
		got, _, _ := c.Notes.GetContent(ctx, note.NoteID)
		if got != src {
			t.Errorf("code content = %q, want %q", got, src)
		}
		t.Logf("code note -> %s (type=%s mime=%s)", note.NoteID, full.Type, full.Mime)
	})

	// 5) Mermaid diagram note (type=mermaid; content is raw mermaid markup).
	t.Run("Mermaid", func(t *testing.T) {
		src := "graph TD;\n  A[Start] --> B{OK?};\n  B -->|yes| C[Done];\n  B -->|no| A;"
		note, err := c.CreateMermaidNote(ctx, root.NoteID, "Flow diagram", src)
		if err != nil {
			t.Fatalf("CreateMermaidNote: %v", err)
		}
		full, _, _ := c.Notes.Get(ctx, note.NoteID)
		if full.Type != trilium.NoteTypeMermaid {
			t.Errorf("note type = %q, want mermaid", full.Type)
		}
		got, _, _ := c.Notes.GetContent(ctx, note.NoteID)
		if got != src {
			t.Errorf("mermaid content = %q, want %q", got, src)
		}
		t.Logf("mermaid note -> %s", note.NoteID)
	})

	// 6) Embedded image (a picture inside a text note via an attachment).
	t.Run("Image", func(t *testing.T) {
		pngBytes := makeTestPNG()
		note, err := c.CreateNote(ctx, root.NoteID, "Image demo",
			trilium.Markdown("# With an embedded picture"),
			trilium.ImageBytes("swatch.png", pngBytes, trilium.WithAlt("a color swatch")),
		)
		if err != nil {
			t.Fatalf("CreateNote with image: %v", err)
		}
		got, _, _ := c.Notes.GetContent(ctx, note.NoteID)
		if !strings.Contains(got, `<figure class="image">`) || !strings.Contains(got, "api/attachments/") {
			t.Fatalf("image markup missing in: %s", got)
		}

		// Pull the attachment ID back out of the rendered HTML and confirm the
		// uploaded bytes round-trip exactly.
		m := regexp.MustCompile(`api/attachments/([A-Za-z0-9_]+)/image/`).FindStringSubmatch(got)
		if m == nil {
			t.Fatalf("could not find attachment id in: %s", got)
		}
		raw, _, err := c.Attachments.GetContent(ctx, m[1])
		if err != nil {
			t.Fatalf("GetContent(attachment %s): %v", m[1], err)
		}
		if !bytes.Equal(raw, pngBytes) {
			t.Errorf("attachment bytes differ: got %d, sent %d", len(raw), len(pngBytes))
		}
		t.Logf("image note -> %s (attachment %s, %d bytes)", note.NoteID, m[1], len(raw))
	})

	// 7) Notes created directly under folders, including a full subtree.
	t.Run("NotesUnderFolders", func(t *testing.T) {
		docs, err := root.EnsurePath(ctx, "Docs")
		if err != nil {
			t.Fatalf("EnsurePath Docs: %v", err)
		}
		child, err := docs.CreateMarkdownNote(ctx, "Nested note", "## Lives under Docs")
		if err != nil {
			t.Fatalf("folder.CreateMarkdownNote: %v", err)
		}
		t.Logf("note under folder Docs -> %s", child.NoteID)

		cookbook, err := root.CreateTree(ctx, trilium.TreeNode{
			Note: trilium.NewNote("Cookbook").AsBook(),
			Children: []trilium.TreeNode{
				{Note: trilium.NewNote("Soups").Markdown("# Soups\n\n- Minestrone")},
				{Note: trilium.NewNote("Mains").Markdown("# Mains\n\n- Risotto")},
			},
		})
		if err != nil {
			t.Fatalf("CreateTree: %v", err)
		}
		kids, err := c.Children(ctx, cookbook.NoteID)
		if err != nil {
			t.Fatalf("Children: %v", err)
		}
		if len(kids) != 2 {
			t.Errorf("Cookbook has %d children, want 2", len(kids))
		}
		t.Logf("tree Cookbook -> %s with %d children", cookbook.NoteID, len(kids))
	})

	// 8) Attributes (labels + relations) attached via the builder.
	t.Run("Attributes", func(t *testing.T) {
		target, err := c.CreateMarkdownNote(ctx, root.NoteID, "Relation target", "target")
		if err != nil {
			t.Fatalf("target note: %v", err)
		}
		note, _, err := root.NewNote(ctx, trilium.NewNote("Labelled note").
			Markdown("Has a label and a relation.").
			Label("status", "draft").
			Relation("references", target.NoteID))
		if err != nil {
			t.Fatalf("NewNote with attributes: %v", err)
		}
		full, _, _ := c.Notes.Get(ctx, note.NoteID)
		var sawLabel, sawRelation bool
		for _, a := range full.Attributes {
			if a.Type == trilium.AttributeLabel && a.Name == "status" {
				sawLabel = true
			}
			if a.Type == trilium.AttributeRelation && a.Name == "references" {
				sawRelation = true
			}
		}
		if !sawLabel || !sawRelation {
			t.Errorf("attributes missing: label=%v relation=%v", sawLabel, sawRelation)
		}
		t.Logf("labelled note -> %s", note.NoteID)
	})

	// 9) Search: substring search and exact-title lookup.
	t.Run("Search", func(t *testing.T) {
		unique := "ZZQuux" + time.Now().Format("150405")
		if _, err := c.CreateMarkdownNote(ctx, root.NoteID, unique, "searchable body"); err != nil {
			t.Fatalf("create searchable note: %v", err)
		}
		// Allow the search index a brief moment to catch up.
		time.Sleep(500 * time.Millisecond)
		note, found, err := c.FindByTitle(ctx, unique)
		if err != nil {
			t.Fatalf("FindByTitle: %v", err)
		}
		if !found || note.Title != unique {
			t.Errorf("FindByTitle(%q) found=%v note=%+v", unique, found, note)
		}
		t.Logf("found note by exact title -> %s", note.NoteID)
	})

	t.Logf("DONE — open Trilium and look for the sandbox folder %q to verify visually", "go-trilliumnotesapi tests …")
}

// makeTestPNG returns a small valid PNG (a 32x32 gradient) for image tests.
func makeTestPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 160, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
