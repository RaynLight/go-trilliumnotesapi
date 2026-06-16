package trilium

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeTree is a minimal in-memory Trilium stub supporting the note get/create
// endpoints, enough to exercise the folder/tree helpers.
type fakeTree struct {
	mu      sync.Mutex
	notes   map[string]*Note
	seq     int
	creates int
}

func newFakeTree() *fakeTree {
	return &fakeTree{notes: map[string]*Note{"root": {NoteID: "root", Title: "root"}}}
}

func (f *fakeTree) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		path := strings.TrimPrefix(r.URL.Path, "/etapi/")
		switch {
		case r.Method == http.MethodPost && path == "create-note":
			var req CreateNoteRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f.seq++
			f.creates++
			id := fmt.Sprintf("n%d", f.seq)
			note := &Note{NoteID: id, Title: req.Title, Type: req.Type}
			f.notes[id] = note
			if parent := f.notes[req.ParentNoteID]; parent != nil {
				parent.ChildNoteIDs = append(parent.ChildNoteIDs, id)
			}
			_ = json.NewEncoder(w).Encode(NoteWithBranch{
				Note:   note,
				Branch: &Branch{BranchID: "b" + id, NoteID: id, ParentNoteID: req.ParentNoteID},
			})

		case r.Method == http.MethodGet && strings.HasPrefix(path, "notes/"):
			id := strings.TrimPrefix(path, "notes/")
			note := f.notes[id]
			if note == nil {
				http.Error(w, `{"status":404,"code":"NOTE_NOT_FOUND"}`, http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(note)

		default:
			http.Error(w, "unexpected: "+r.Method+" "+path, http.StatusInternalServerError)
		}
	})
}

func TestEnsurePathCreatesAndIsIdempotent(t *testing.T) {
	ft := newFakeTree()
	srv := httptest.NewServer(ft.handler())
	defer srv.Close()

	c, err := New(srv.URL, "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	folder, err := c.EnsureFolder(ctx, "A/B/C")
	if err != nil {
		t.Fatalf("EnsureFolder: %v", err)
	}
	if ft.creates != 3 {
		t.Errorf("first EnsureFolder made %d creates, want 3", ft.creates)
	}
	leaf := folder.NoteID

	// Re-running must reuse the existing folders and create nothing new.
	folder2, err := c.EnsureFolder(ctx, "A/B/C")
	if err != nil {
		t.Fatalf("EnsureFolder (2): %v", err)
	}
	if ft.creates != 3 {
		t.Errorf("second EnsureFolder made extra creates: total %d, want 3", ft.creates)
	}
	if folder2.NoteID != leaf {
		t.Errorf("second EnsureFolder returned %q, want %q", folder2.NoteID, leaf)
	}

	// A diverging path reuses the shared prefix and only creates the new leaf.
	if _, err := c.EnsureFolder(ctx, "A/B/D"); err != nil {
		t.Fatalf("EnsureFolder (3): %v", err)
	}
	if ft.creates != 4 {
		t.Errorf("diverging EnsureFolder total creates = %d, want 4", ft.creates)
	}
}

func TestSplitPath(t *testing.T) {
	got := splitPath(" /A//B/ C / ")
	want := []string{"A", "B", "C"}
	if len(got) != len(want) {
		t.Fatalf("splitPath = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("segment %d = %q, want %q", i, got[i], want[i])
		}
	}
}
