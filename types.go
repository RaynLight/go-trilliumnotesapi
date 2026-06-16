package trilium

// NoteType is the type of a Trilium note.
type NoteType string

const (
	NoteTypeText        NoteType = "text"  // body is HTML
	NoteTypeCode        NoteType = "code"  // body is plain source; pair with a Mime
	NoteTypeImage       NoteType = "image" // body is binary image data
	NoteTypeFile        NoteType = "file"  // body is an arbitrary binary file
	NoteTypeBook        NoteType = "book"  // container/folder rendered as a list of children
	NoteTypeRender      NoteType = "render"
	NoteTypeSearch      NoteType = "search"
	NoteTypeRelationMap NoteType = "relationMap"
	NoteTypeNoteMap     NoteType = "noteMap"
	NoteTypeMermaid     NoteType = "mermaid"
	NoteTypeCanvas      NoteType = "canvas"
	NoteTypeWebView     NoteType = "webView"
)

// AttributeType distinguishes a label from a relation.
type AttributeType string

const (
	AttributeLabel    AttributeType = "label"
	AttributeRelation AttributeType = "relation"
)

// ExportFormat selects the serialization used by NotesService.Export.
type ExportFormat string

const (
	ExportHTML     ExportFormat = "html"
	ExportMarkdown ExportFormat = "markdown"
)

// Note is a Trilium note as returned by the ETAPI.
//
// Timestamps are kept as strings because Trilium emits a non-RFC3339 format
// (e.g. "2026-06-16 20:18:11.930+0100"); keeping them as strings avoids lossy
// round-tripping.
type Note struct {
	NoteID          string       `json:"noteId,omitempty"`
	Title           string       `json:"title,omitempty"`
	Type            NoteType     `json:"type,omitempty"`
	Mime            string       `json:"mime,omitempty"`
	IsProtected     bool         `json:"isProtected,omitempty"`
	BlobID          string       `json:"blobId,omitempty"`
	Attributes      []*Attribute `json:"attributes,omitempty"`
	ParentNoteIDs   []string     `json:"parentNoteIds,omitempty"`
	ChildNoteIDs    []string     `json:"childNoteIds,omitempty"`
	ParentBranchIDs []string     `json:"parentBranchIds,omitempty"`
	ChildBranchIDs  []string     `json:"childBranchIds,omitempty"`
	DateCreated     string       `json:"dateCreated,omitempty"`
	DateModified    string       `json:"dateModified,omitempty"`
	UTCDateCreated  string       `json:"utcDateCreated,omitempty"`
	UTCDateModified string       `json:"utcDateModified,omitempty"`
}

// IsFolder reports whether the note has children. Trilium has no dedicated
// folder type, so a "folder" is just a note with child notes.
func (n *Note) IsFolder() bool { return len(n.ChildNoteIDs) > 0 }

// Branch is the placement of a note under a parent note. The same note can be
// "cloned" into multiple places, each represented by a branch.
type Branch struct {
	BranchID        string `json:"branchId,omitempty"`
	NoteID          string `json:"noteId,omitempty"`
	ParentNoteID    string `json:"parentNoteId,omitempty"`
	Prefix          string `json:"prefix,omitempty"`
	NotePosition    int    `json:"notePosition,omitempty"`
	IsExpanded      bool   `json:"isExpanded,omitempty"`
	UTCDateModified string `json:"utcDateModified,omitempty"`
}

// Attribute is a label or relation attached to a note.
type Attribute struct {
	AttributeID     string        `json:"attributeId,omitempty"`
	NoteID          string        `json:"noteId,omitempty"`
	Type            AttributeType `json:"type,omitempty"`
	Name            string        `json:"name,omitempty"`  // must not contain whitespace
	Value           string        `json:"value,omitempty"` // for relations this is the target noteId
	Position        int           `json:"position,omitempty"`
	IsInheritable   bool          `json:"isInheritable,omitempty"`
	UTCDateModified string        `json:"utcDateModified,omitempty"`
}

// Attachment is a binary or text blob owned by a note (or a revision). Embedded
// images are stored as attachments with Role == "image".
type Attachment struct {
	AttachmentID    string `json:"attachmentId,omitempty"`
	OwnerID         string `json:"ownerId,omitempty"` // owning noteId or revisionId
	Role            string `json:"role,omitempty"`    // conventionally "image" or "file"
	Mime            string `json:"mime,omitempty"`
	Title           string `json:"title,omitempty"`
	Position        int    `json:"position,omitempty"`
	BlobID          string `json:"blobId,omitempty"`
	ContentLength   int    `json:"contentLength,omitempty"`
	DateModified    string `json:"dateModified,omitempty"`
	UTCDateModified string `json:"utcDateModified,omitempty"`
}

// AppInfo describes the running Trilium instance (returned by /app-info).
type AppInfo struct {
	AppVersion             string `json:"appVersion"`
	DBVersion              int    `json:"dbVersion"`
	NodeVersion            string `json:"nodeVersion"`
	SyncVersion            int    `json:"syncVersion"`
	BuildDate              string `json:"buildDate"`
	BuildRevision          string `json:"buildRevision"`
	DataDirectory          string `json:"dataDirectory"`
	ClipperProtocolVersion string `json:"clipperProtocolVersion"`
	UTCDateTime            string `json:"utcDateTime"`
}

// NoteWithBranch is the {note, branch} pair returned by create-note and import.
type NoteWithBranch struct {
	Note   *Note   `json:"note"`
	Branch *Branch `json:"branch"`
}

// CreateNoteRequest is the body for POST /create-note. ParentNoteID, Title,
// Type and Content are required by the ETAPI (Content may be an empty
// placeholder for binary notes).
type CreateNoteRequest struct {
	ParentNoteID   string   `json:"parentNoteId"`
	Title          string   `json:"title"`
	Type           NoteType `json:"type"`
	Content        string   `json:"content"`
	Mime           string   `json:"mime,omitempty"`
	NotePosition   *int     `json:"notePosition,omitempty"`
	Prefix         string   `json:"prefix,omitempty"`
	IsExpanded     *bool    `json:"isExpanded,omitempty"`
	NoteID         string   `json:"noteId,omitempty"`
	BranchID       string   `json:"branchId,omitempty"`
	DateCreated    string   `json:"dateCreated,omitempty"`
	UTCDateCreated string   `json:"utcDateCreated,omitempty"`
}

// UpdateNoteRequest is the body for PATCH /notes/{noteId}. Only non-nil fields
// are sent. Note content is updated separately via PutContent.
type UpdateNoteRequest struct {
	Title *string   `json:"title,omitempty"`
	Type  *NoteType `json:"type,omitempty"`
	Mime  *string   `json:"mime,omitempty"`
}

// CreateBranchRequest is the body for POST /branches.
type CreateBranchRequest struct {
	NoteID       string `json:"noteId"`
	ParentNoteID string `json:"parentNoteId"`
	Prefix       string `json:"prefix,omitempty"`
	NotePosition *int   `json:"notePosition,omitempty"`
	IsExpanded   *bool  `json:"isExpanded,omitempty"`
	BranchID     string `json:"branchId,omitempty"`
}

// UpdateBranchRequest is the body for PATCH /branches/{branchId}. Per the
// ETAPI, only prefix, notePosition and isExpanded are updatable.
type UpdateBranchRequest struct {
	Prefix       *string `json:"prefix,omitempty"`
	NotePosition *int    `json:"notePosition,omitempty"`
	IsExpanded   *bool   `json:"isExpanded,omitempty"`
}

// CreateAttributeRequest is the body for POST /attributes.
type CreateAttributeRequest struct {
	NoteID        string        `json:"noteId"`
	Type          AttributeType `json:"type"`
	Name          string        `json:"name"`
	Value         string        `json:"value,omitempty"`
	Position      *int          `json:"position,omitempty"`
	IsInheritable bool          `json:"isInheritable,omitempty"`
	AttributeID   string        `json:"attributeId,omitempty"`
}

// UpdateAttributeRequest is the body for PATCH /attributes/{attributeId}.
type UpdateAttributeRequest struct {
	Value    *string `json:"value,omitempty"`
	Position *int    `json:"position,omitempty"`
}

// CreateAttachmentRequest is the body for POST /attachments. Content must be
// the empty string here: the binary payload is uploaded separately via
// AttachmentsService.PutContent. OwnerID is the noteId the attachment belongs to.
type CreateAttachmentRequest struct {
	OwnerID  string `json:"ownerId"`
	Role     string `json:"role"`
	Mime     string `json:"mime"`
	Title    string `json:"title,omitempty"`
	Position *int   `json:"position,omitempty"`
	Content  string `json:"content"`
}

// UpdateAttachmentRequest is the body for PATCH /attachments/{attachmentId}.
// Per the ETAPI, only role, mime, title and position are updatable.
type UpdateAttachmentRequest struct {
	Role     *string `json:"role,omitempty"`
	Mime     *string `json:"mime,omitempty"`
	Title    *string `json:"title,omitempty"`
	Position *int    `json:"position,omitempty"`
}

// SearchOptions controls a note search (GET /notes). Search is the query, which
// may be plain text or a Trilium search expression such as
// `#book and note.title *=* "go"`.
type SearchOptions struct {
	Search               string // the query / search expression (required)
	FastSearch           bool   // search only note titles, not content
	IncludeArchivedNotes bool
	AncestorNoteID       string // limit results to descendants of this note
	AncestorDepth        string // depth expression relative to the ancestor, e.g. "eq1", "lt3"
	OrderBy              string // e.g. "title", "dateModified", "#myLabel"
	OrderDirection       string // "asc" or "desc"
	Limit                int    // 0 means no limit
	Debug                bool   // include debug info in the server response
}
