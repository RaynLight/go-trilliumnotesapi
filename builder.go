package trilium

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

type labelKV struct{ name, value string }
type relationKV struct{ name, target string }

// NoteBuilder composes a note's title, content and metadata fluently. Methods
// return the receiver so calls can be chained:
//
//	nb := trilium.NewNote("Release notes").
//	    Markdown("# v1.0\n\nShipped.").
//	    Code("go", `fmt.Println("hi")`).
//	    ImageFile("diagram.png").
//	    Label("version", "1.0")
//
// Build is pure (the only I/O is reading files passed to ImageFile); the
// resulting BuiltNote is materialized against the server by Client.CreateBuilt
// or Folder.NewNote.
type NoteBuilder struct {
	title     string
	noteType  NoteType
	mime      string
	sections  []Content
	labels    []labelKV
	relations []relationKV
	prefix    string
	position  *int
	expanded  *bool
	rawMode   bool // body is raw text (code/mermaid notes), not rendered HTML
}

// BuiltNote is the result of NoteBuilder.Build: a ready create-note request plus
// the images and attributes that must be created to complete the note. The
// request's ParentNoteID is filled in by the materializer.
type BuiltNote struct {
	Request   *CreateNoteRequest
	images    []pendingImage
	labels    []labelKV
	relations []relationKV
}

// NewNote starts building a note with the given title.
func NewNote(title string) *NoteBuilder { return &NoteBuilder{title: title} }

// Add appends arbitrary Content sections (the same values accepted by CreateNote).
func (n *NoteBuilder) Add(sections ...Content) *NoteBuilder {
	n.sections = append(n.sections, sections...)
	return n
}

// Markdown appends a Markdown section.
func (n *NoteBuilder) Markdown(md string) *NoteBuilder { return n.Add(Markdown(md)) }

// HTML appends a raw HTML section.
func (n *NoteBuilder) HTML(raw string) *NoteBuilder { return n.Add(HTML(raw)) }

// Text appends a plain-text paragraph.
func (n *NoteBuilder) Text(text string) *NoteBuilder { return n.Add(Text(text)) }

// Heading appends an HTML heading (level clamped to 1–6).
func (n *NoteBuilder) Heading(level int, text string) *NoteBuilder {
	return n.Add(Heading(level, text))
}

// Code appends a code block with an optional language hint.
func (n *NoteBuilder) Code(lang, src string) *NoteBuilder { return n.Add(Code(lang, src)) }

// Image embeds an image from bytes with an explicit title, MIME type and alt
// text. Pass an empty mime to infer it from the title/content.
func (n *NoteBuilder) Image(title, mime string, data []byte, alt string) *NoteBuilder {
	return n.Add(imageSection{title: title, mime: mime, data: data, alt: alt})
}

// ImageFile embeds an image read from a local path with optional alt text.
func (n *NoteBuilder) ImageFile(path, alt string) *NoteBuilder {
	return n.Add(imageSection{path: path, title: baseName(path), alt: alt})
}

// AsCode makes this a code note (type=code) with the given MIME type, such as
// "text/x-go" or "application/json". The body must consist only of Text/Code
// sections; Markdown, HTML, headings and images are rejected at Build time.
func (n *NoteBuilder) AsCode(mime string) *NoteBuilder {
	n.rawMode = true
	n.noteType = NoteTypeCode
	n.mime = mime
	return n
}

// AsMermaid makes this a Mermaid diagram note (type=mermaid). The body is the
// raw Mermaid markup (e.g. "graph TD; A-->B"); add it with Text. Markdown,
// HTML, headings and images are rejected at Build time.
func (n *NoteBuilder) AsMermaid() *NoteBuilder {
	n.rawMode = true
	n.noteType = NoteTypeMermaid
	return n
}

// AsBook makes this a book/container note, commonly used as a folder.
func (n *NoteBuilder) AsBook() *NoteBuilder {
	n.noteType = NoteTypeBook
	return n
}

// Type sets an explicit note type (overrides the default of "text").
func (n *NoteBuilder) Type(t NoteType) *NoteBuilder {
	n.noteType = t
	return n
}

// Mime sets the note's MIME type.
func (n *NoteBuilder) Mime(mime string) *NoteBuilder {
	n.mime = mime
	return n
}

// Label adds a label attribute (#name=value) to be created with the note.
func (n *NoteBuilder) Label(name, value string) *NoteBuilder {
	n.labels = append(n.labels, labelKV{name: name, value: value})
	return n
}

// Relation adds a relation attribute (~name -> targetNoteID) to the note.
func (n *NoteBuilder) Relation(name, targetNoteID string) *NoteBuilder {
	n.relations = append(n.relations, relationKV{name: name, target: targetNoteID})
	return n
}

// Prefix sets the branch prefix used when the note is placed in the tree.
func (n *NoteBuilder) Prefix(prefix string) *NoteBuilder {
	n.prefix = prefix
	return n
}

// Position sets the note's position among its siblings.
func (n *NoteBuilder) Position(pos int) *NoteBuilder {
	n.position = &pos
	return n
}

// Expanded sets whether the note is expanded in the tree.
func (n *NoteBuilder) Expanded(expanded bool) *NoteBuilder {
	n.expanded = &expanded
	return n
}

// Build validates the builder and renders its content. It performs no network
// I/O (it may read image files referenced via ImageFile/ImageBytes-from-path).
func (n *NoteBuilder) Build() (*BuiltNote, error) {
	if strings.TrimSpace(n.title) == "" {
		return nil, fmt.Errorf("trilium: note title is required")
	}

	if n.rawMode {
		src, err := rawText(n.sections)
		if err != nil {
			return nil, err
		}
		mime := n.mime
		if mime == "" && n.noteType == NoteTypeCode {
			mime = "text/plain"
		}
		return &BuiltNote{
			Request: &CreateNoteRequest{
				Title:        n.title,
				Type:         n.noteType,
				Content:      src,
				Mime:         mime,
				Prefix:       n.prefix,
				NotePosition: n.position,
				IsExpanded:   n.expanded,
			},
			labels:    n.labels,
			relations: n.relations,
		}, nil
	}

	cb := &contentBuilder{}
	for _, s := range n.sections {
		cb.apply(s)
	}
	if cb.err != nil {
		return nil, cb.err
	}

	noteType := n.noteType
	if noteType == "" {
		noteType = NoteTypeText
	}
	content := cb.sb.String()
	if content == "" {
		content = "<p></p>" // Trilium requires non-empty content
	}

	return &BuiltNote{
		Request: &CreateNoteRequest{
			Title:        n.title,
			Type:         noteType,
			Content:      content,
			Mime:         n.mime,
			Prefix:       n.prefix,
			NotePosition: n.position,
			IsExpanded:   n.expanded,
		},
		images:    cb.images,
		labels:    n.labels,
		relations: n.relations,
	}, nil
}

// CreateNote is the one-shot, zero-ceremony way to create a note. It builds a
// text note from the given content sections, uploads any embedded images, and
// attaches them — all in the right order.
//
//	note, err := client.CreateNote(ctx, parentID, "Notes",
//	    trilium.Markdown("# Title"),
//	    trilium.Code("go", src),
//	    trilium.ImageFile("pic.png"),
//	)
func (c *Client) CreateNote(ctx context.Context, parentNoteID, title string, body ...Content) (*Note, error) {
	built, err := NewNote(title).Add(body...).Build()
	if err != nil {
		return nil, err
	}
	note, _, err := c.CreateBuilt(ctx, parentNoteID, built)
	return note, err
}

// CreateMarkdownNote creates a text note whose body is rendered from Markdown.
// It is shorthand for CreateNote(ctx, parentNoteID, title, Markdown(md)).
func (c *Client) CreateMarkdownNote(ctx context.Context, parentNoteID, title, md string) (*Note, error) {
	return c.CreateNote(ctx, parentNoteID, title, Markdown(md))
}

// CreateCodeNote creates a code note (type=code) with raw source and a MIME type
// such as "text/x-go" or "application/json". An empty mime defaults to
// "text/plain".
func (c *Client) CreateCodeNote(ctx context.Context, parentNoteID, title, mime, source string) (*Note, error) {
	if mime == "" {
		mime = "text/plain"
	}
	out, _, err := c.Notes.Create(ctx, &CreateNoteRequest{
		ParentNoteID: parentNoteID,
		Title:        title,
		Type:         NoteTypeCode,
		Content:      source,
		Mime:         mime,
	})
	if err != nil {
		return nil, err
	}
	return out.Note, nil
}

// CreateMermaidNote creates a Mermaid diagram note (type=mermaid). source is the
// raw Mermaid markup, for example:
//
//	graph TD;
//	  A[Start] --> B{OK?};
//	  B -->|yes| C[Done];
//	  B -->|no| A;
func (c *Client) CreateMermaidNote(ctx context.Context, parentNoteID, title, source string) (*Note, error) {
	out, _, err := c.Notes.Create(ctx, &CreateNoteRequest{
		ParentNoteID: parentNoteID,
		Title:        title,
		Type:         NoteTypeMermaid,
		Content:      source,
	})
	if err != nil {
		return nil, err
	}
	return out.Note, nil
}

// CreateBuilt materializes a BuiltNote under the given parent: it creates the
// note, uploads and rewrites embedded images, and creates labels/relations. On
// error it returns whatever note/branch were created so the caller can clean up.
func (c *Client) CreateBuilt(ctx context.Context, parentNoteID string, built *BuiltNote) (*Note, *Branch, error) {
	if built == nil || built.Request == nil {
		return nil, nil, fmt.Errorf("trilium: nil built note")
	}
	req := *built.Request
	req.ParentNoteID = parentNoteID

	out, _, err := c.Notes.Create(ctx, &req)
	if err != nil {
		return nil, nil, err
	}
	note, branch := out.Note, out.Branch

	if len(built.images) > 0 {
		repl, err := c.uploadImages(ctx, note.NoteID, built.images)
		if err != nil {
			return note, branch, err
		}
		finalHTML := strings.NewReplacer(repl...).Replace(req.Content)
		if _, err := c.Notes.PutContent(ctx, note.NoteID, finalHTML); err != nil {
			return note, branch, err
		}
	}

	if err := c.applyAttributes(ctx, note.NoteID, built.labels, built.relations); err != nil {
		return note, branch, err
	}
	return note, branch, nil
}

// SetContent replaces an existing note's content from content sections,
// uploading any embedded images. It is the update-side counterpart of CreateNote.
func (c *Client) SetContent(ctx context.Context, noteID string, body ...Content) error {
	cb := &contentBuilder{}
	for _, s := range body {
		cb.apply(s)
	}
	if cb.err != nil {
		return cb.err
	}
	content := cb.sb.String()
	if content == "" {
		content = "<p></p>"
	}
	if len(cb.images) > 0 {
		repl, err := c.uploadImages(ctx, noteID, cb.images)
		if err != nil {
			return err
		}
		content = strings.NewReplacer(repl...).Replace(content)
	}
	_, err := c.Notes.PutContent(ctx, noteID, content)
	return err
}

// AddImage appends a single image to the end of an existing text note's body.
// img must be an image Content (ImageFile or ImageBytes).
func (c *Client) AddImage(ctx context.Context, noteID string, img Content) error {
	if _, ok := img.(imageSection); !ok {
		return fmt.Errorf("trilium: AddImage requires an image content (ImageFile or ImageBytes)")
	}
	cb := &contentBuilder{}
	cb.apply(img)
	if cb.err != nil {
		return cb.err
	}
	repl, err := c.uploadImages(ctx, noteID, cb.images)
	if err != nil {
		return err
	}
	snippet := strings.NewReplacer(repl...).Replace(cb.sb.String())

	existing, _, err := c.Notes.GetContent(ctx, noteID)
	if err != nil {
		return err
	}
	_, err = c.Notes.PutContent(ctx, noteID, existing+snippet)
	return err
}

// uploadImages creates the attachments (or image notes) for the given pending
// images and returns the old/new replacement pairs (placeholder -> real URL)
// for use with strings.NewReplacer.
func (c *Client) uploadImages(ctx context.Context, noteID string, imgs []pendingImage) ([]string, error) {
	repl := make([]string, 0, len(imgs)*2)
	for _, img := range imgs {
		imgMime := img.mime
		if imgMime == "" {
			imgMime = sniffMime(img.title, img.data)
		}

		var src string
		switch c.imageMode {
		case ImageAsChildNote:
			out, _, err := c.Notes.Create(ctx, &CreateNoteRequest{
				ParentNoteID: noteID,
				Title:        img.title,
				Type:         NoteTypeImage,
				Content:      img.title, // placeholder; real bytes uploaded next
				Mime:         imgMime,
			})
			if err != nil {
				return nil, fmt.Errorf("trilium: create image note %q: %w", img.title, err)
			}
			if _, err := c.Notes.PutContentBytes(ctx, out.Note.NoteID, img.data); err != nil {
				return nil, fmt.Errorf("trilium: upload image note %q: %w", img.title, err)
			}
			src = "api/images/" + out.Note.NoteID + "/" + url.PathEscape(img.title)
		default: // ImageAsAttachment
			att, _, err := c.Attachments.Create(ctx, &CreateAttachmentRequest{
				OwnerID: noteID,
				Role:    "image",
				Mime:    imgMime,
				Title:   img.title,
				Content: "",
			})
			if err != nil {
				return nil, fmt.Errorf("trilium: create image attachment %q: %w", img.title, err)
			}
			if _, err := c.Attachments.PutContent(ctx, att.AttachmentID, img.data); err != nil {
				return nil, fmt.Errorf("trilium: upload image attachment %q: %w", img.title, err)
			}
			// Trilium tracks attachment usage by scanning the note's HTML for the
			// "api/attachments/{id}/" URL we splice in below, so no extra relation
			// is needed (and a relation cannot point at an attachment ID anyway).
			src = "api/attachments/" + att.AttachmentID + "/image/" + url.PathEscape(img.title)
		}
		repl = append(repl, img.placeholder, src)
	}
	return repl, nil
}

// applyAttributes creates the given labels and relations on a note.
func (c *Client) applyAttributes(ctx context.Context, noteID string, labels []labelKV, relations []relationKV) error {
	for _, l := range labels {
		if _, _, err := c.Attributes.Create(ctx, &CreateAttributeRequest{
			NoteID: noteID,
			Type:   AttributeLabel,
			Name:   l.name,
			Value:  l.value,
		}); err != nil {
			return fmt.Errorf("trilium: create label %q: %w", l.name, err)
		}
	}
	for _, r := range relations {
		if _, _, err := c.Attributes.Create(ctx, &CreateAttributeRequest{
			NoteID: noteID,
			Type:   AttributeRelation,
			Name:   r.name,
			Value:  r.target,
		}); err != nil {
			return fmt.Errorf("trilium: create relation %q: %w", r.name, err)
		}
	}
	return nil
}
