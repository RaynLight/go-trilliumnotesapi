// Package trilium is an easy-to-use Go client for the Trilium Notes ETAPI
// (the External REST API exposed by a Trilium / TriliumNext server).
//
// It lets you connect to a Trilium server with an ETAPI token and
// programmatically search notes, build a folder structure, and create notes
// whose content can include Markdown, code blocks, and embedded images — all
// without touching the Trilium UI.
//
// # Layers
//
// The package is organised in three layers, from highest to lowest level:
//
//   - Ergonomic facade — Connect, FindNotes, EnsurePath, CreateNote and the
//     NoteBuilder. These one-liners cover the common cases and hide the
//     fiddly bits (the image upload dance, tree walking, Markdown rendering).
//   - Pure builders — NewNote(...).Markdown(...).Code(...).Image(...) compose
//     an HTML body plus a list of pending images with zero I/O, so they are
//     trivial to unit test.
//   - Transport services — Client.Notes, Client.Branches, Client.Attributes,
//     Client.Attachments and Client.Auth map 1:1 onto the ETAPI endpoints and
//     are the escape hatch when you need full control.
//
// # Quick start
//
//	ctx := context.Background()
//	client, err := trilium.Connect(ctx, "http://localhost:8080", os.Getenv("TRILIUM_TOKEN"))
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Ensure a folder structure exists (idempotent).
//	folder, err := client.EnsureFolder(ctx, "Projects/2026/Q2")
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Create a note with Markdown, a code block and an embedded image.
//	note, err := client.CreateNote(ctx, folder.NoteID, "Release notes",
//	    trilium.Markdown("# v1.0\n\nShipped today."),
//	    trilium.Code("go", `fmt.Println("hello")`),
//	    trilium.ImageFile("./diagram.png"),
//	)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Println("created", note.NoteID)
//
// # Folders
//
// Trilium has no dedicated "folder" type: a folder is simply a note that has
// child notes. The Folder helper and EnsurePath/EnsureFolder reflect that —
// they create ordinary notes and place children under them via branches.
package trilium
