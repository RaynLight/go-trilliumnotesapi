package trilium

import (
	"bytes"
	"html"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// mdConverter renders Markdown to HTML. GitHub-flavored Markdown is enabled
// (tables, strikethrough, task lists, autolinks). WithUnsafe lets authors embed
// raw HTML in their Markdown, which is expected for note authoring.
var mdConverter = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(gmhtml.WithUnsafe()),
)

// renderMarkdown converts Markdown source to an HTML fragment suitable for a
// Trilium text note. If rendering fails for any reason, the input is returned
// escaped inside a paragraph so malformed Markdown can never inject markup.
func renderMarkdown(md string) string {
	var buf bytes.Buffer
	if err := mdConverter.Convert([]byte(md), &buf); err != nil {
		return "<p>" + html.EscapeString(md) + "</p>"
	}
	return buf.String()
}

// renderCodeBlock renders a fenced code block in the form Trilium uses inside
// text notes: <pre><code class="language-xxx">...</code></pre>.
func renderCodeBlock(lang, src string) string {
	var sb strings.Builder
	sb.WriteString("<pre><code")
	if cls := langClass(lang); cls != "" {
		sb.WriteString(` class="language-`)
		sb.WriteString(cls)
		sb.WriteString(`"`)
	}
	sb.WriteString(">")
	sb.WriteString(html.EscapeString(src))
	sb.WriteString("</code></pre>")
	return sb.String()
}

// langClass normalizes a language hint to a safe CSS class suffix, keeping only
// characters valid in a language identifier (e.g. "C++" -> "c++", "Go" -> "go").
func langClass(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	var sb strings.Builder
	for _, r := range lang {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '+', r == '#', r == '-':
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// sniffMime determines a MIME type from a file name (by extension) and falls
// back to content sniffing, then to application/octet-stream.
func sniffMime(name string, data []byte) string {
	if name != "" {
		if t := mime.TypeByExtension(filepath.Ext(name)); t != "" {
			return strings.TrimSpace(strings.SplitN(t, ";", 2)[0])
		}
	}
	if len(data) > 0 {
		return strings.TrimSpace(strings.SplitN(http.DetectContentType(data), ";", 2)[0])
	}
	return "application/octet-stream"
}
