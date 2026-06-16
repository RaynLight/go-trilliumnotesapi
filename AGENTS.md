# AGENTS.md — guide for AI agents working with go-trilliumnotesapi

This file orients an AI agent (or any developer) to this library quickly and
points out the non-obvious things that will otherwise cause bugs. If you change
behavior, keep this file and the `README.md` in sync.

## What this library is

A Go client for the **Trilium Notes ETAPI** (server REST API). Module
`github.com/RaynLight/go-trilliumnotesapi`, package name `trilium`. It lets you
authenticate with a token and create/find notes, folders, and rich content
(Markdown, code, images, Mermaid) programmatically.

```go
import trilium "github.com/RaynLight/go-trilliumnotesapi"
```

## Mental model (read this first)

- **A "folder" is not a type.** It is just a note that has child notes. To make
  a folder, create a note (usually `text`) and put children under it. Use
  `EnsureFolder`/`EnsurePath` (idempotent) rather than creating duplicates.
- **The tree root note id is `"root"`** (also `trilium.RootNoteID`).
- **Text notes store HTML, not Markdown.** When you pass `Markdown(...)`, the
  library renders it to HTML (goldmark, GitHub-flavored) before upload.
- **Three layers** (use the highest that fits):
  1. Facade one-liners on `*Client` / `Folder`.
  2. Pure `NoteBuilder` (`NewNote(...)...Build()`), no network I/O.
  3. Transport services (`client.Notes`, `.Branches`, `.Attributes`,
     `.Attachments`, `.Auth`) — one method per ETAPI endpoint.
- **Every network call takes a `context.Context` and returns an error.**
  Transport methods return `(value, *Response, error)`; facade helpers drop the
  `*Response`.

## The 30-second API map

Construct:
```go
c, err := trilium.Connect(ctx, baseURL, token)        // New + ping /app-info
c, err := trilium.New(baseURL, token, opts...)         // no I/O
c, err := trilium.Login(ctx, baseURL, password, opts...) // get a token from a password
```

Find:
```go
c.FindNotes(ctx, query, opt...SearchOptions) ([]*Note, error)
c.FindByTitle(ctx, title) (*Note, bool, error)   // exact match; bool=found
c.Note(ctx, id) (*Note, error)
c.Children(ctx, parentID) ([]*Note, error)
```

Folders / tree:
```go
c.EnsureFolder(ctx, "A/B/C") (Folder, error)            // idempotent, from root
c.EnsureFolderUnder(ctx, parentID, "A/B") (Folder, error)
c.Root(); c.FolderAt(noteID)                            // Folder handles
f.EnsurePath(ctx, "X/Y"); f.CreateFolder(ctx, title)
f.CreateTree(ctx, TreeNode{Note: *NoteBuilder, Children: []TreeNode})
```

Create content (all create a note and return it):
```go
c.CreateNote(ctx, parentID, title, body ...Content) (*Note, error)
c.CreateMarkdownNote(ctx, parentID, title, md) (*Note, error)
c.CreateCodeNote(ctx, parentID, title, mime, source) (*Note, error)
c.CreateMermaidNote(ctx, parentID, title, source) (*Note, error)
// Same set exists on Folder: f.CreateNote / f.CreateMarkdownNote / f.CreateCodeNote / f.CreateMermaidNote
```

`Content` values for `CreateNote`/`SetContent` (compose freely):
```go
trilium.Markdown(md)        trilium.HTML(raw)       trilium.Text(s)
trilium.Heading(level, s)   trilium.Code(lang, src)
trilium.ImageFile(path, ...ImageOption)   trilium.ImageBytes(name, data, ...ImageOption)
// ImageOption: trilium.WithAlt(s), trilium.WithMime(s), trilium.WithTitle(s)
```

Fluent builder (adds labels/relations, positioning, special types):
```go
nb := trilium.NewNote(title).
    Markdown(md).Code(lang, src).ImageFile(path, alt).
    Label(name, value).Relation(name, targetNoteID).
    Prefix(p).Position(n).Expanded(true)
nb.AsCode(mime)   // whole-note code; body must be Text/Code only
nb.AsMermaid()    // whole-note mermaid; body is raw markup via .Text(...)
nb.AsBook()       // container/book note
note, branch, err := folder.NewNote(ctx, nb)   // or built, _ := nb.Build(); c.CreateBuilt(...)
```

Update / append:
```go
c.SetContent(ctx, noteID, body ...Content) error   // replace body
c.AddImage(ctx, noteID, trilium.ImageFile(path)) error
```

Raw endpoints (escape hatch): `c.Notes.*`, `c.Branches.*`, `c.Attributes.*`,
`c.Attachments.*`, `c.Auth.*`, plus `c.AppInfo`, `c.Ping`, `c.CreateBackup`.

## Gotchas verified against a live server (do not "fix" these)

1. **Binary uploads MUST be `application/octet-stream`.** `Notes.PutContentBytes`
   and `Attachments.PutContent` take *no* mime argument and always send
   octet-stream + `Content-Transfer-Encoding: binary`. Sending the real mime
   (e.g. `image/png`) makes Trilium's body parser drop the payload →
   `500 ... Cannot set null content`. The stored mime is set at *create* time
   (the `Mime` field of the create request), not on the content PUT.
2. **Embedded images use an attachment + an in-content URL, never a relation.**
   The flow: create note → `POST /attachments {ownerId, role:"image", content:""}`
   → `PUT .../content` raw bytes → splice
   `<figure class="image"><img src="api/attachments/{id}/image/{title}"></figure>`
   (relative, no `/etapi` prefix) → `PUT` the note content. Do **not** create an
   `imageLink` relation to the attachment id — relation values must be note ids,
   so that 404s. `CreateNote`/`SetContent`/`AddImage` already do all of this.
3. **Auth header is the bare token** (`Authorization: <token>`). Text content is
   PUT as `text/plain`. The `/etapi` prefix is added to the base URL for you.
4. **Mermaid is its own note type** (`NoteTypeMermaid`); the content is the raw
   Mermaid markup, not HTML. Use `CreateMermaidNote` or `NewNote(...).AsMermaid()`.

## Security behavior to preserve

- `http://` to a non-loopback host is rejected unless `WithInsecureTransport()`.
- The default HTTP client refuses redirects that change scheme/host (prevents
  token leak on an `https→http` downgrade). A caller-supplied `WithHTTPClient`
  keeps its own redirect policy.

## Errors

Non-2xx → `*trilium.APIError` (`HTTPStatus`, `Code`, `Message`, `Method`, `URL`).
Use `trilium.IsNotFound(err)`, `IsUnauthorized(err)`, `HasHTTPStatus(err, code)`,
`ErrorCode(err)`, or `errors.As(err, &apiErr)`.

## Where things live

```
client.go      Client, New/Connect/Login, request plumbing (do), redirect/transport guards
options.go     functional options (WithHTTPClient, WithTimeout, WithImageMode, WithInsecureTransport, ...)
types.go       wire types: Note, Branch, Attribute, Attachment, AppInfo, request structs, enums
notes.go       NotesService (create/search/get/update/delete/content/import/export/revision/calendar)
branches.go    BranchesService    attributes.go AttributesService    attachments.go AttachmentsService
auth.go        AuthService + AppInfo/Ping/CreateBackup
search.go      SearchOptions + FindNotes/FindByTitle/Note/Children
content.go     Content interface + section types + image handling
builder.go     NoteBuilder, BuiltNote, CreateNote/CreateBuilt/SetContent/AddImage, uploadImages
tree.go        Folder, EnsureFolder/EnsurePath/CreateFolder/CreateTree
markdown.go    Markdown→HTML (goldmark), code-block rendering, mime sniffing
errors.go      APIError, ConfigError, helpers
```

## Testing & conventions

- `go test -race ./...` runs the unit tests (httptest-backed; no server needed).
- Live tests in `integration_test.go` (`package trilium_test`, black-box) run only
  when `TRILIUM_TOKEN` is set: `source .env && go test -run TestLive -v ./...`.
  They create a timestamped sandbox folder and intentionally do not clean up.
- Keep it gofmt-clean, `go vet`-clean, and staticcheck-clean. Prefer stdlib;
  goldmark is the only third-party dependency.
- Secrets (`.env`) and local exploration (`/scratch/`) are gitignored — never
  commit a token or server address.
