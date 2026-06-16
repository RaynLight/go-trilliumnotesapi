package trilium

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// NotesService maps the note-related ETAPI endpoints. Access it via Client.Notes.
type NotesService service

// Create creates a note and places it in the tree (POST /create-note). It
// returns the new note together with the branch that positions it.
func (s *NotesService) Create(ctx context.Context, req *CreateNoteRequest) (*NoteWithBranch, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPost, "create-note", req)
	if err != nil {
		return nil, nil, err
	}
	var out NoteWithBranch
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	if out.Note == nil {
		return nil, resp, fmt.Errorf("trilium: create-note succeeded but returned no note")
	}
	return &out, resp, nil
}

// Search returns notes matching opt (GET /notes).
func (s *NotesService) Search(ctx context.Context, opt *SearchOptions) ([]*Note, *Response, error) {
	if opt == nil {
		opt = &SearchOptions{}
	}
	httpReq, err := s.client.newRequest(ctx, http.MethodGet, "notes?"+opt.values().Encode(), nil)
	if err != nil {
		return nil, nil, err
	}
	var out struct {
		Results []*Note `json:"results"`
	}
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return out.Results, resp, nil
}

// Get returns a single note by ID (GET /notes/{noteId}).
func (s *NotesService) Get(ctx context.Context, noteID string) (*Note, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodGet, "notes/"+url.PathEscape(noteID), nil)
	if err != nil {
		return nil, nil, err
	}
	var out Note
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Update patches a note's metadata (PATCH /notes/{noteId}). Use PutContent to
// change the body.
func (s *NotesService) Update(ctx context.Context, noteID string, req *UpdateNoteRequest) (*Note, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPatch, "notes/"+url.PathEscape(noteID), req)
	if err != nil {
		return nil, nil, err
	}
	var out Note
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Delete deletes a note (DELETE /notes/{noteId}).
func (s *NotesService) Delete(ctx context.Context, noteID string) (*Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodDelete, "notes/"+url.PathEscape(noteID), nil)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}

// GetContent returns a note's content as a string (GET /notes/{noteId}/content).
// For text notes this is HTML; for code notes it is the raw source.
func (s *NotesService) GetContent(ctx context.Context, noteID string) (string, *Response, error) {
	httpReq, err := s.client.newRawRequest(ctx, http.MethodGet, "notes/"+url.PathEscape(noteID)+"/content", "", nil, false)
	if err != nil {
		return "", nil, err
	}
	var out string
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return "", resp, err
	}
	return out, resp, nil
}

// GetContentStream streams a note's content into w.
func (s *NotesService) GetContentStream(ctx context.Context, noteID string, w io.Writer) (*Response, error) {
	httpReq, err := s.client.newRawRequest(ctx, http.MethodGet, "notes/"+url.PathEscape(noteID)+"/content", "", nil, false)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, w)
}

// PutContent replaces a text/code note's content (PUT /notes/{noteId}/content).
// The body is sent as text/plain, as the ETAPI expects.
func (s *NotesService) PutContent(ctx context.Context, noteID, content string) (*Response, error) {
	httpReq, err := s.client.newRawRequest(ctx, http.MethodPut, "notes/"+url.PathEscape(noteID)+"/content", "text/plain", bytes.NewReader([]byte(content)), false)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}

// PutContentBytes uploads raw binary content for a note (e.g. an image or file
// note). Trilium requires the body to be sent as application/octet-stream with
// Content-Transfer-Encoding: binary, so that is always used; the note's stored
// MIME type is set when the note is created or via Update.
func (s *NotesService) PutContentBytes(ctx context.Context, noteID string, data []byte) (*Response, error) {
	httpReq, err := s.client.newRawRequest(ctx, http.MethodPut, "notes/"+url.PathEscape(noteID)+"/content", "application/octet-stream", bytes.NewReader(data), true)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}

// Export streams a ZIP export of the note subtree into w
// (GET /notes/{noteId}/export). An empty format defaults to the server default.
func (s *NotesService) Export(ctx context.Context, noteID string, format ExportFormat, w io.Writer) (*Response, error) {
	ref := "notes/" + url.PathEscape(noteID) + "/export"
	if format != "" {
		ref += "?format=" + url.QueryEscape(string(format))
	}
	httpReq, err := s.client.newRawRequest(ctx, http.MethodGet, ref, "", nil, false)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, w)
}

// Import imports a ZIP archive read from r into the given note
// (POST /notes/{noteId}/import). An empty contentType defaults to
// application/octet-stream.
func (s *NotesService) Import(ctx context.Context, noteID string, r io.Reader, contentType string) (*NoteWithBranch, *Response, error) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	httpReq, err := s.client.newRawRequest(ctx, http.MethodPost, "notes/"+url.PathEscape(noteID)+"/import", contentType, r, true)
	if err != nil {
		return nil, nil, err
	}
	var out NoteWithBranch
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	if out.Note == nil {
		return nil, resp, fmt.Errorf("trilium: import succeeded but returned no note")
	}
	return &out, resp, nil
}

// CreateRevision snapshots the current state of a note as a revision
// (POST /notes/{noteId}/revision).
func (s *NotesService) CreateRevision(ctx context.Context, noteID string) (*Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPost, "notes/"+url.PathEscape(noteID)+"/revision", nil)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}

// Inbox returns the inbox note for the given date (GET /inbox/{date}).
func (s *NotesService) Inbox(ctx context.Context, date string) (*Note, *Response, error) {
	return s.specialNote(ctx, "inbox/"+url.PathEscape(date))
}

// DayNote returns the day note for the given YYYY-MM-DD date.
func (s *NotesService) DayNote(ctx context.Context, date string) (*Note, *Response, error) {
	return s.specialNote(ctx, "calendar/days/"+url.PathEscape(date))
}

// WeekNote returns the week note for the given date.
func (s *NotesService) WeekNote(ctx context.Context, date string) (*Note, *Response, error) {
	return s.specialNote(ctx, "calendar/weeks/"+url.PathEscape(date))
}

// MonthNote returns the month note for the given YYYY-MM month.
func (s *NotesService) MonthNote(ctx context.Context, month string) (*Note, *Response, error) {
	return s.specialNote(ctx, "calendar/months/"+url.PathEscape(month))
}

// YearNote returns the year note for the given YYYY year.
func (s *NotesService) YearNote(ctx context.Context, year string) (*Note, *Response, error) {
	return s.specialNote(ctx, "calendar/years/"+url.PathEscape(year))
}

func (s *NotesService) specialNote(ctx context.Context, ref string) (*Note, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodGet, ref, nil)
	if err != nil {
		return nil, nil, err
	}
	var out Note
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}
