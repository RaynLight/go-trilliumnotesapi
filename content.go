package trilium

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
)

// Content is a single piece of note body content. Values are created with the
// package-level constructors Markdown, HTML, Text, Heading, Code, ImageFile and
// ImageBytes, and passed to Client.CreateNote / Client.SetContent or appended
// to a NoteBuilder. The interface is sealed (its method is unexported) so the
// set of content kinds is fixed.
type Content interface {
	isContent()
}

type (
	mdSection      struct{ md string }
	htmlSection    struct{ raw string }
	textSection    struct{ text string }
	headingSection struct {
		level int
		text  string
	}
	codeSection struct {
		lang string
		src  string
	}
	imageSection struct {
		title string
		mime  string
		alt   string
		path  string // when set, data is read from disk at render time
		data  []byte
	}
)

func (mdSection) isContent()      {}
func (htmlSection) isContent()    {}
func (textSection) isContent()    {}
func (headingSection) isContent() {}
func (codeSection) isContent()    {}
func (imageSection) isContent()   {}

// Markdown adds a Markdown section, rendered to HTML (GitHub-flavored).
func Markdown(md string) Content { return mdSection{md: md} }

// HTML adds a raw HTML section, inserted verbatim.
func HTML(raw string) Content { return htmlSection{raw: raw} }

// Text adds a plain-text paragraph; the text is HTML-escaped.
func Text(text string) Content { return textSection{text: text} }

// Heading adds an HTML heading. level is clamped to the range 1–6.
func Heading(level int, text string) Content { return headingSection{level: level, text: text} }

// Code adds a code block with an optional language hint (e.g. "go", "python").
func Code(lang, src string) Content { return codeSection{lang: lang, src: src} }

// ImageOption customizes an embedded image (alt text, MIME type, title).
type ImageOption func(*imageSection)

// WithAlt sets the image's alt text (recommended for accessibility).
func WithAlt(alt string) ImageOption { return func(s *imageSection) { s.alt = alt } }

// WithMime sets the image's MIME type explicitly instead of inferring it.
func WithMime(mime string) ImageOption { return func(s *imageSection) { s.mime = mime } }

// WithTitle overrides the image's title (the file name shown in Trilium).
func WithTitle(title string) ImageOption { return func(s *imageSection) { s.title = title } }

// ImageFile embeds an image read from a local file path. The file is read when
// the content is rendered (during note creation). The image title defaults to
// the file's base name. Use options like WithAlt to add alt text.
func ImageFile(path string, opts ...ImageOption) Content {
	s := imageSection{path: path, title: filepath.Base(path)}
	for _, o := range opts {
		o(&s)
	}
	return s
}

// ImageBytes embeds an image from in-memory bytes. name is used as the image
// title and to infer the MIME type from its extension. Use options like WithAlt
// to add alt text.
func ImageBytes(name string, data []byte, opts ...ImageOption) Content {
	s := imageSection{title: name, data: data}
	for _, o := range opts {
		o(&s)
	}
	return s
}

// pendingImage is an image awaiting upload during note materialization. Its
// placeholder appears in the rendered HTML and is replaced with the real
// image URL once the attachment (or image note) has been created.
type pendingImage struct {
	placeholder string
	title       string
	mime        string
	data        []byte
	alt         string
}

// contentBuilder accumulates rendered HTML and the images that must be uploaded
// to satisfy it. It is a pure value: the only I/O is reading image files
// referenced via ImageFile.
type contentBuilder struct {
	sb     strings.Builder
	images []pendingImage
	err    error
}

func (cb *contentBuilder) fail(format string, args ...any) {
	if cb.err == nil {
		cb.err = fmt.Errorf("trilium: "+format, args...)
	}
}

// apply renders a single Content value into the builder.
func (cb *contentBuilder) apply(c Content) {
	switch v := c.(type) {
	case mdSection:
		cb.sb.WriteString(renderMarkdown(v.md))
	case htmlSection:
		cb.sb.WriteString(v.raw)
	case textSection:
		cb.sb.WriteString("<p>")
		cb.sb.WriteString(html.EscapeString(v.text))
		cb.sb.WriteString("</p>")
	case headingSection:
		level := v.level
		if level < 1 {
			level = 1
		} else if level > 6 {
			level = 6
		}
		fmt.Fprintf(&cb.sb, "<h%d>%s</h%d>", level, html.EscapeString(v.text), level)
	case codeSection:
		cb.sb.WriteString(renderCodeBlock(v.lang, v.src))
	case imageSection:
		cb.applyImage(v)
	}
}

func (cb *contentBuilder) applyImage(v imageSection) {
	data := v.data
	if data == nil && v.path != "" {
		b, err := os.ReadFile(v.path)
		if err != nil {
			cb.fail("read image %q: %v", v.path, err)
			return
		}
		data = b
	}
	if len(data) == 0 {
		cb.fail("image %q has no data", firstNonEmpty(v.title, v.path))
		return
	}

	title := firstNonEmpty(v.title, baseName(v.path), "image")
	imgMime := v.mime
	if imgMime == "" {
		imgMime = sniffMime(firstNonEmpty(v.path, title), data)
	}

	placeholder := fmt.Sprintf("{{trilium-img-%d}}", len(cb.images))
	cb.images = append(cb.images, pendingImage{
		placeholder: placeholder,
		title:       title,
		mime:        imgMime,
		data:        data,
		alt:         v.alt,
	})

	// Wrap in <figure class="image"> — the structure Trilium's CKEditor uses for
	// block images, so embedded images render natively in the UI.
	cb.sb.WriteString(`<figure class="image"><img src="`)
	cb.sb.WriteString(placeholder)
	cb.sb.WriteString(`"`)
	if v.alt != "" {
		cb.sb.WriteString(` alt="`)
		cb.sb.WriteString(html.EscapeString(v.alt))
		cb.sb.WriteString(`"`)
	}
	cb.sb.WriteString("></figure>")
}

// rawText extracts the raw (unrendered) source for code notes. Only Text and
// Code sections are valid; anything else yields an error.
func rawText(sections []Content) (string, error) {
	var sb strings.Builder
	for _, c := range sections {
		switch v := c.(type) {
		case textSection:
			sb.WriteString(v.text)
		case codeSection:
			sb.WriteString(v.src)
		default:
			return "", fmt.Errorf("trilium: a code note cannot contain %s content", contentKind(c))
		}
	}
	return sb.String(), nil
}

func contentKind(c Content) string {
	switch c.(type) {
	case mdSection:
		return "markdown"
	case htmlSection:
		return "HTML"
	case textSection:
		return "text"
	case headingSection:
		return "heading"
	case codeSection:
		return "code"
	case imageSection:
		return "image"
	default:
		return "unknown"
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func baseName(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}
