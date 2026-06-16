# go-trilliumnotesapi

An easy-to-use Go client for the [Trilium Notes](https://github.com/TriliumNext/Notes)
**ETAPI** (the server's External REST API). Connect with a token and
programmatically search notes, build folder structures, and create notes whose
content can include **Markdown**, **code blocks**, **embedded images**, and
**Mermaid diagrams** — all without touching the Trilium UI.

```go
client, _ := trilium.Connect(ctx, "http://localhost:8080", token)

folder, _ := client.EnsureFolder(ctx, "Projects/2026/Q2")

client.CreateNote(ctx, folder.NoteID, "Release notes",
    trilium.Markdown("# v1.0\n\nShipped today."),
    trilium.Code("go", `fmt.Println("hello")`),
    trilium.ImageFile("./diagram.png", trilium.WithAlt("architecture")),
)
```

> **Status:** v0.1.0. Verified end-to-end against a live **TriliumNext 0.103.0**
> server (folders, markdown, code, images, mermaid, trees, attributes, search).
> The API may still be refined before v1.
>
> **🤖 Building on this with an AI agent?** Read [`AGENTS.md`](./AGENTS.md) — a
> compact, task-oriented guide to the whole library and its gotchas.

## Install

```sh
go get github.com/RaynLight/go-trilliumnotesapi
```

```go
import trilium "github.com/RaynLight/go-trilliumnotesapi"
```

Requires Go 1.24+. The only dependency is
[`yuin/goldmark`](https://github.com/yuin/goldmark) for Markdown rendering.

## Getting a token

In Trilium: **Options → ETAPI → Create new ETAPI token**. Then pass the token to
`Connect`, or exchange a password for one programmatically:

```go
client, err := trilium.Login(ctx, "http://localhost:8080", "my-password")
// client now holds a freshly issued token (also returned by client.Auth.Login)
```

## Concepts

- **There are no folders.** In Trilium a "folder" is simply a note that has
  child notes. `Folder`, `EnsureFolder`, and `EnsurePath` reflect that — they
  create ordinary notes and nest children under them via *branches*.
- **Markdown is rendered client-side.** Trilium text notes store HTML, so the
  library converts Markdown → HTML for you (GitHub-flavored) before uploading.
- **Three layers, one package:**
  1. **Ergonomic facade** — `Connect`, `FindNotes`, `EnsureFolder`,
     `CreateNote`, `CreateMarkdownNote`, `CreateCodeNote`, `CreateMermaidNote`,
     `NoteBuilder`. Covers the common cases in one line.
  2. **Pure builders** — `NewNote(...).Markdown(...).Code(...).ImageFile(...)`
     compose an HTML body + pending images with no network I/O.
  3. **Transport services** — `client.Notes`, `client.Branches`,
     `client.Attributes`, `client.Attachments`, `client.Auth` map 1:1 onto the
     ETAPI endpoints and are the escape hatch for full control.

## Recipes

### Find notes

```go
// Trilium search expression or plain text.
notes, _ := client.FindNotes(ctx, `#todo and note.title *=* "release"`)

// Exact title lookup (robust to quotes in the title).
note, found, _ := client.FindByTitle(ctx, "Inbox")

// Direct children of a note.
kids, _ := client.Children(ctx, note.NoteID)
```

### Create a folder structure (idempotent)

```go
// Creates any missing segments; reuses what already exists.
q2, _ := client.EnsureFolder(ctx, "Projects/2026/Q2")
kickoff, _ := q2.CreateMarkdownNote(ctx, "Kickoff", "## Agenda\n\n1. Scope")
```

### Markdown, code blocks, and images in one note

```go
note, _ := client.CreateNote(ctx, parentID, "Design doc",
    trilium.Markdown("# Overview\n\nRich text, a list:\n- a\n- b"),
    trilium.Code("python", "print('hi')"),
    trilium.ImageFile("./architecture.png", trilium.WithAlt("system diagram")),
    trilium.ImageBytes("chart.png", pngBytes),
)
```

Or the fluent builder, which also supports labels and relations:

```go
nb := trilium.NewNote("Design doc").
    Markdown("# Overview").
    Code("go", src).
    ImageFile("diagram.png", "system diagram").
    Label("status", "draft").
    Relation("author", authorNoteID)

note, branch, _ := folder.NewNote(ctx, nb)
```

### Dedicated note types

```go
md,  _ := client.CreateMarkdownNote(ctx, parentID, "Notes", "# Title\n\nbody")
code, _ := client.CreateCodeNote(ctx, parentID, "main.go", "text/x-go", goSource)

// Mermaid diagram (its own note type; content is raw mermaid markup).
diag, _ := client.CreateMermaidNote(ctx, parentID, "Flow", `graph TD;
  A[Start] --> B{OK?};
  B -->|yes| C[Done];
  B -->|no| A;`)
```

### Build a whole subtree at once

```go
_, _ = client.Root().CreateTree(ctx, trilium.TreeNode{
    Note: trilium.NewNote("Cookbook").AsBook(),
    Children: []trilium.TreeNode{
        {Note: trilium.NewNote("Soups").Markdown("# Soups")},
        {Note: trilium.NewNote("Mains").Markdown("# Mains")},
    },
})
```

### Update content / append an image later

```go
_ = client.SetContent(ctx, note.NoteID, trilium.Markdown("# Replaced body"))
_ = client.AddImage(ctx, note.NoteID, trilium.ImageFile("extra.png"))
```

### Drop down to the raw ETAPI

```go
out, resp, err := client.Notes.Create(ctx, &trilium.CreateNoteRequest{
    ParentNoteID: "root", Title: "Manual", Type: trilium.NoteTypeText, Content: "<p>hi</p>",
})
_ = resp.StatusCode // the *http.Response is available when you need it
```

## How images are embedded

By default each embedded image is stored as an **attachment** (`role=image`) of
its note — the same mechanism the Trilium editor uses. The library performs the
required steps for you:

1. create the note (its body still holds image placeholders),
2. `POST /attachments` with empty content, then `PUT .../content` with the raw
   bytes as `application/octet-stream` (Trilium rejects any other Content-Type
   for binary uploads),
3. rewrite the body so each image becomes
   `<figure class="image"><img src="api/attachments/{id}/image/{title}"></figure>`
   and `PUT` the final HTML.

No extra relation is created — Trilium tracks the attachment by the URL in the
note's HTML. To store images as child notes instead, construct the client with
`trilium.WithImageMode(trilium.ImageAsChildNote)`.

## Note types

`NoteTypeText` (HTML), `NoteTypeCode` (+ MIME), `NoteTypeImage`, `NoteTypeFile`,
`NoteTypeBook` (container), `NoteTypeMermaid`, `NoteTypeCanvas`,
`NoteTypeRender`, `NoteTypeSearch`, `NoteTypeRelationMap`, `NoteTypeNoteMap`,
`NoteTypeWebView`. Any type is reachable via `client.Notes.Create`.

## Configuration

```go
client, err := trilium.New("http://localhost:8080", token,
    trilium.WithTimeout(15*time.Second),
    trilium.WithUserAgent("my-app/1.0"),
    trilium.WithHTTPClient(customClient),
    trilium.WithImageMode(trilium.ImageAsChildNote),
    trilium.WithInsecureTransport(), // allow http:// to a non-loopback host
)
```

`New` does no I/O. `Connect` additionally pings `/app-info` to verify the server
and token. The `/etapi` path is added to your base URL automatically.

## Security

This client carries a bearer credential (your ETAPI token), so it is careful
with it:

- **Plaintext to remote hosts is refused.** `http://` to a non-loopback host is
  rejected unless you pass `WithInsecureTransport()`. `http://localhost` and
  other loopback addresses are always allowed; `https://` is always allowed.
- **Credential-leaking redirects are blocked.** On the library's own HTTP
  client, redirects that change scheme or host (e.g. an `https → http` downgrade
  on the same host) are refused so the token is never re-sent in the clear. If
  you supply your own client via `WithHTTPClient`, its redirect policy is yours.
- The token is sent only as the `Authorization` header and never logged or put
  in a URL. `*APIError` includes the request method/URL but not the token.

## Error handling

Non-2xx responses become a typed `*APIError`:

```go
note, err := client.Note(ctx, id)
if trilium.IsNotFound(err) { /* ... */ }

var apiErr *trilium.APIError
if errors.As(err, &apiErr) {
    log.Printf("HTTP %d / %s: %s", apiErr.HTTPStatus, apiErr.Code, apiErr.Message)
}
```

Helpers: `IsNotFound`, `IsUnauthorized`, `HasHTTPStatus(err, code)`, `ErrorCode(err)`.

## Examples

Runnable programs live under [`examples/`](./examples):

```sh
export TRILIUM_URL=http://localhost:8080
export TRILIUM_TOKEN=your-etapi-token
go run ./examples/quickstart
go run ./examples/search "note.type = text"
```

## Testing

```sh
go test -race ./...   # unit tests (no server needed)
go vet ./...
gofmt -l .
```

**Live integration tests** exercise the full feature set against a real server.
They are skipped unless `TRILIUM_TOKEN` is set, and they do **not** clean up
(everything goes under a timestamped `go-trilliumnotesapi tests …` folder so you
can verify it in the UI):

```sh
# put TRILIUM_URL and TRILIUM_TOKEN in a (gitignored) .env, then:
source .env && go test -run TestLive -v ./...
```

## License

[MIT](./LICENSE)
