package trilium

import (
	"context"
	"strings"
)

// RootNoteID is the ID of Trilium's tree root note.
const RootNoteID = "root"

// Folder is a lightweight handle to a note used as a container for other notes.
// Trilium has no folder type — a folder is just a note with children — so a
// Folder is simply a note ID plus the client that created it.
type Folder struct {
	NoteID string
	client *Client
}

// Root returns a handle to the tree root.
func (c *Client) Root() Folder { return Folder{NoteID: RootNoteID, client: c} }

// FolderAt returns a handle to an existing note treated as a folder.
func (c *Client) FolderAt(noteID string) Folder { return Folder{NoteID: noteID, client: c} }

// EnsureFolder ensures a "/"-separated folder path exists under the tree root,
// creating any missing segments, and returns a handle to the deepest folder.
// It is idempotent: existing folders are reused by matching child titles.
//
//	folder, err := client.EnsureFolder(ctx, "Projects/2026/Q2")
func (c *Client) EnsureFolder(ctx context.Context, path string) (Folder, error) {
	return c.Root().EnsurePath(ctx, path)
}

// EnsureFolderUnder is like EnsureFolder but starts from parentNoteID instead of
// the tree root.
func (c *Client) EnsureFolderUnder(ctx context.Context, parentNoteID, path string) (Folder, error) {
	return c.FolderAt(parentNoteID).EnsurePath(ctx, path)
}

// EnsurePath walks/creates a "/"-separated path beneath this folder, returning a
// handle to the deepest folder. Segments are matched against direct children by
// exact title, so repeated calls never create duplicates.
func (f Folder) EnsurePath(ctx context.Context, path string) (Folder, error) {
	current := f
	for _, segment := range splitPath(path) {
		next, err := current.ensureChild(ctx, segment)
		if err != nil {
			return Folder{}, err
		}
		current = next
	}
	return current, nil
}

// CreateFolder creates a new child folder (a text note with empty body) and
// returns a handle to it. Unlike EnsurePath it does not check for an existing
// folder with the same title.
func (f Folder) CreateFolder(ctx context.Context, title string) (Folder, error) {
	out, _, err := f.client.Notes.Create(ctx, &CreateNoteRequest{
		ParentNoteID: f.NoteID,
		Title:        title,
		Type:         NoteTypeText,
		Content:      "<p></p>",
	})
	if err != nil {
		return Folder{}, err
	}
	return Folder{NoteID: out.Note.NoteID, client: f.client}, nil
}

// NewNote builds and creates a note inside this folder, returning the created
// note and its branch.
func (f Folder) NewNote(ctx context.Context, nb *NoteBuilder) (*Note, *Branch, error) {
	built, err := nb.Build()
	if err != nil {
		return nil, nil, err
	}
	return f.client.CreateBuilt(ctx, f.NoteID, built)
}

// CreateNote is a convenience wrapper that creates a note from content sections
// directly inside this folder.
func (f Folder) CreateNote(ctx context.Context, title string, body ...Content) (*Note, error) {
	return f.client.CreateNote(ctx, f.NoteID, title, body...)
}

// CreateMarkdownNote creates a Markdown-rendered text note inside this folder.
func (f Folder) CreateMarkdownNote(ctx context.Context, title, md string) (*Note, error) {
	return f.client.CreateMarkdownNote(ctx, f.NoteID, title, md)
}

// CreateCodeNote creates a code note inside this folder.
func (f Folder) CreateCodeNote(ctx context.Context, title, mime, source string) (*Note, error) {
	return f.client.CreateCodeNote(ctx, f.NoteID, title, mime, source)
}

// CreateMermaidNote creates a Mermaid diagram note inside this folder.
func (f Folder) CreateMermaidNote(ctx context.Context, title, source string) (*Note, error) {
	return f.client.CreateMermaidNote(ctx, f.NoteID, title, source)
}

// TreeNode describes a note and its children for CreateTree.
type TreeNode struct {
	Note     *NoteBuilder
	Children []TreeNode
}

// CreateTree creates a note subtree rooted at node beneath this folder. It
// returns the root note that was created. Creation is depth-first; on error the
// partially created root note is returned.
func (f Folder) CreateTree(ctx context.Context, node TreeNode) (*Note, error) {
	note, _, err := f.NewNote(ctx, node.Note)
	if err != nil {
		return nil, err
	}
	child := Folder{NoteID: note.NoteID, client: f.client}
	for _, ch := range node.Children {
		if _, err := child.CreateTree(ctx, ch); err != nil {
			return note, err
		}
	}
	return note, nil
}

// ensureChild returns the direct child of f with the given title, creating it as
// a folder if it does not exist.
func (f Folder) ensureChild(ctx context.Context, title string) (Folder, error) {
	children, err := f.client.Children(ctx, f.NoteID)
	if err != nil {
		return Folder{}, err
	}
	for _, child := range children {
		if child.Title == title {
			return Folder{NoteID: child.NoteID, client: f.client}, nil
		}
	}
	return f.CreateFolder(ctx, title)
}

// splitPath splits a "/"-separated path into non-empty, trimmed segments.
func splitPath(path string) []string {
	parts := strings.Split(path, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
