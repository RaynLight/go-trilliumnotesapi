package trilium

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newTestClient returns a client pointed at an httptest server running handler.
func newTestClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestPingSendsTokenAndParsesAppInfo(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/etapi/app-info" {
			t.Errorf("path = %q, want /etapi/app-info", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "tok" {
			t.Errorf("Authorization = %q, want tok", got)
		}
		_ = json.NewEncoder(w).Encode(AppInfo{AppVersion: "0.99.0", DBVersion: 228})
	}))

	info, err := c.Ping(context.Background())
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if info.AppVersion != "0.99.0" || info.DBVersion != 228 {
		t.Errorf("AppInfo = %+v", info)
	}
}

func TestSearchParsesResults(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("search"); got != "hello" {
			t.Errorf("search = %q, want hello", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []*Note{{NoteID: "abc", Title: "Hello"}},
		})
	}))

	notes, err := c.FindNotes(context.Background(), "hello")
	if err != nil {
		t.Fatalf("FindNotes: %v", err)
	}
	if len(notes) != 1 || notes[0].NoteID != "abc" {
		t.Errorf("notes = %+v", notes)
	}
}

func TestAPIErrorDecoded(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": 404, "code": "NOTE_NOT_FOUND", "message": "not found",
		})
	}))

	_, err := c.Note(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error")
	}
	if !IsNotFound(err) {
		t.Errorf("IsNotFound = false for %v", err)
	}
	if code := ErrorCode(err); code != "NOTE_NOT_FOUND" {
		t.Errorf("ErrorCode = %q, want NOTE_NOT_FOUND", code)
	}
}

func TestPutContentUsesTextPlain(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %q, want PUT", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "text/plain" {
			t.Errorf("Content-Type = %q, want text/plain", ct)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	if _, err := c.Notes.PutContent(context.Background(), "abc", "<p>hi</p>"); err != nil {
		t.Fatalf("PutContent: %v", err)
	}
}

// TestCreateNoteWithImageDoesTheDance verifies the full create -> attach ->
// upload -> link -> rewrite sequence and that the final content references the
// real attachment URL rather than the placeholder.
func TestCreateNoteWithImageDoesTheDance(t *testing.T) {
	var (
		sawCreateNote, sawAttachmentCreate, sawAttachmentContent bool
		finalContent                                             string
	)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/etapi/create-note":
			sawCreateNote = true
			var req CreateNoteRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if !strings.Contains(req.Content, "{{trilium-img-0}}") {
				t.Errorf("initial create-note content should contain placeholder, got %q", req.Content)
			}
			_ = json.NewEncoder(w).Encode(NoteWithBranch{
				Note:   &Note{NoteID: "note1", Title: req.Title},
				Branch: &Branch{BranchID: "br1", NoteID: "note1"},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/etapi/attachments":
			sawAttachmentCreate = true
			var req CreateAttachmentRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Content != "" {
				t.Errorf("attachment create Content should be empty, got %q", req.Content)
			}
			if req.Role != "image" {
				t.Errorf("attachment role = %q, want image", req.Role)
			}
			_ = json.NewEncoder(w).Encode(Attachment{AttachmentID: "att1", OwnerID: req.OwnerID, Role: req.Role})

		case r.Method == http.MethodPut && r.URL.Path == "/etapi/attachments/att1/content":
			sawAttachmentContent = true
			// Trilium requires binary content as application/octet-stream; any
			// other Content-Type makes its body parser drop the payload.
			if ct := r.Header.Get("Content-Type"); ct != "application/octet-stream" {
				t.Errorf("attachment content-type = %q, want application/octet-stream", ct)
			}
			if cte := r.Header.Get("Content-Transfer-Encoding"); cte != "binary" {
				t.Errorf("Content-Transfer-Encoding = %q, want binary", cte)
			}
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodPost && r.URL.Path == "/etapi/attributes":
			// An embedded attachment image must NOT create an attribute: a
			// relation value has to be a noteId, never an attachmentId. This
			// case guards against the regression where we did.
			var req CreateAttributeRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			t.Errorf("unexpected attribute create for image embed: %+v", req)
			w.WriteHeader(http.StatusBadRequest)

		case r.Method == http.MethodPut && r.URL.Path == "/etapi/notes/note1/content":
			b, _ := io.ReadAll(r.Body)
			finalContent = string(b)
			w.WriteHeader(http.StatusNoContent)

		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	c := newTestClient(t, handler)
	note, err := c.CreateNote(context.Background(), "root", "With image",
		ImageBytes("pic.png", []byte{0x89, 'P', 'N', 'G'}),
	)
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if note.NoteID != "note1" {
		t.Errorf("note id = %q, want note1", note.NoteID)
	}
	if !sawCreateNote || !sawAttachmentCreate || !sawAttachmentContent {
		t.Errorf("missing call: create=%v attach=%v content=%v",
			sawCreateNote, sawAttachmentCreate, sawAttachmentContent)
	}
	if strings.Contains(finalContent, "{{trilium-img-0}}") {
		t.Errorf("final content still has placeholder: %q", finalContent)
	}
	if !strings.Contains(finalContent, "api/attachments/att1/image/pic.png") {
		t.Errorf("final content missing real image URL: %q", finalContent)
	}
}
