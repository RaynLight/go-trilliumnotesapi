package trilium

import (
	"strings"
	"testing"
)

func TestBuildMarkdownRendersHTML(t *testing.T) {
	built, err := NewNote("Title").Markdown("# Hi\n\nbody").Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if built.Request.Type != NoteTypeText {
		t.Errorf("type = %q, want %q", built.Request.Type, NoteTypeText)
	}
	if !strings.Contains(built.Request.Content, "<h1>Hi</h1>") {
		t.Errorf("content missing rendered heading: %q", built.Request.Content)
	}
	if len(built.images) != 0 {
		t.Errorf("expected no images, got %d", len(built.images))
	}
}

func TestBuildCodeBlockHasLanguageClass(t *testing.T) {
	built, err := NewNote("Title").Code("Go", "fmt.Println()").Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := `<pre><code class="language-go">fmt.Println()</code></pre>`
	if !strings.Contains(built.Request.Content, want) {
		t.Errorf("content = %q, want it to contain %q", built.Request.Content, want)
	}
}

func TestBuildImageRecordsPendingImageAndPlaceholder(t *testing.T) {
	built, err := NewNote("Title").
		Image("pic.png", "", []byte{0x89, 'P', 'N', 'G'}, "a picture").
		Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(built.images) != 1 {
		t.Fatalf("images = %d, want 1", len(built.images))
	}
	img := built.images[0]
	if img.title != "pic.png" {
		t.Errorf("title = %q, want pic.png", img.title)
	}
	if img.mime != "image/png" {
		t.Errorf("mime = %q, want image/png", img.mime)
	}
	if !strings.Contains(built.Request.Content, `<img src="`+img.placeholder+`"`) {
		t.Errorf("content missing image placeholder: %q", built.Request.Content)
	}
	if !strings.Contains(built.Request.Content, `alt="a picture"`) {
		t.Errorf("content missing alt text: %q", built.Request.Content)
	}
}

func TestBuildEmptyTitleFails(t *testing.T) {
	if _, err := NewNote("   ").Markdown("x").Build(); err == nil {
		t.Fatal("expected error for empty title")
	}
}

func TestBuildDefaultsToEmptyParagraph(t *testing.T) {
	built, err := NewNote("Empty").Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if built.Request.Content != "<p></p>" {
		t.Errorf("content = %q, want <p></p>", built.Request.Content)
	}
}

func TestBuildCodeNote(t *testing.T) {
	built, err := NewNote("script").AsCode("text/x-go").Text("package main").Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if built.Request.Type != NoteTypeCode {
		t.Errorf("type = %q, want code", built.Request.Type)
	}
	if built.Request.Content != "package main" {
		t.Errorf("content = %q, want raw source", built.Request.Content)
	}
	if built.Request.Mime != "text/x-go" {
		t.Errorf("mime = %q, want text/x-go", built.Request.Mime)
	}
}

func TestBuildCodeNoteRejectsMarkdown(t *testing.T) {
	if _, err := NewNote("script").AsCode("text/x-go").Markdown("# nope").Build(); err == nil {
		t.Fatal("expected error: code note cannot contain markdown")
	}
}

func TestLangClassSanitizes(t *testing.T) {
	cases := map[string]string{
		"Go":          "go",
		"C++":         "c++",
		"C#":          "c#",
		"java script": "javascript",
		"  Python ":   "python",
	}
	for in, want := range cases {
		if got := langClass(in); got != want {
			t.Errorf("langClass(%q) = %q, want %q", in, got, want)
		}
	}
}
