package trilium

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestValidateTransport(t *testing.T) {
	cases := []struct {
		name    string
		baseURL string
		opts    []Option
		wantErr bool
	}{
		{"loopback http ok", "http://localhost:8080", nil, false},
		{"loopback ip http ok", "http://127.0.0.1:9000", nil, false},
		{"https remote ok", "https://notes.example.com", nil, false},
		{"remote http rejected", "http://notes.example.com", nil, true},
		{"remote http opt-in ok", "http://notes.example.com", []Option{WithInsecureTransport()}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New(tc.baseURL, "tok", tc.opts...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("New(%q) err = %v, wantErr = %v", tc.baseURL, err, tc.wantErr)
			}
		})
	}
}

func TestSameOriginRedirectPolicy(t *testing.T) {
	mkReq := func(raw string) *http.Request {
		u, _ := url.Parse(raw)
		return &http.Request{URL: u}
	}
	orig := mkReq("https://host:8080/etapi/notes")

	if err := sameOriginRedirect(mkReq("https://host:8080/x"), []*http.Request{orig}); err != nil {
		t.Errorf("same origin should be allowed, got %v", err)
	}
	if err := sameOriginRedirect(mkReq("http://host:8080/x"), []*http.Request{orig}); err == nil {
		t.Error("https->http downgrade should be refused")
	}
	if err := sameOriginRedirect(mkReq("https://evil:8080/x"), []*http.Request{orig}); err == nil {
		t.Error("cross-host redirect should be refused")
	}
}

func TestCreateNoteNilNoteReturnsErrorNotPanic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{}`)) // valid JSON, but no "note" key
	}))
	defer srv.Close()

	c, err := New(srv.URL, "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Must return an error rather than panicking on a nil Note.
	if _, err := c.CreateNote(context.Background(), "root", "x", Text("hi")); err == nil {
		t.Fatal("expected error when create-note returns no note")
	}
}

func TestTriliumQuote(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{`plain`, `"plain"`, true},
		{`has "double"`, `'has "double"'`, true},
		{`has 'single'`, `"has 'single'"`, true},
		{"has \"both\" and 'single'", "`has \"both\" and 'single'`", true},
		{"all \" ' ` quotes", "", false},
	}
	for _, tc := range cases {
		got, ok := triliumQuote(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("triliumQuote(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestFindByTitleExactFiltersSubstringMatches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The library uses a substring (*=*) match; the server returns several
		// partial matches and FindByTitle must pick the exact one.
		_, _ = w.Write([]byte(`{"results":[{"noteId":"a","title":"Meeting notes"},{"noteId":"b","title":"Meeting"}]}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, "tok")
	note, found, err := c.FindByTitle(context.Background(), "Meeting")
	if err != nil || !found {
		t.Fatalf("FindByTitle: found=%v err=%v", found, err)
	}
	if note.NoteID != "b" {
		t.Errorf("matched %q, want exact-title note b", note.NoteID)
	}
}
