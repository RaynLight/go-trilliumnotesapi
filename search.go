package trilium

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// values renders the search options into URL query parameters.
func (o *SearchOptions) values() url.Values {
	v := url.Values{}
	v.Set("search", o.Search)
	if o.FastSearch {
		v.Set("fastSearch", "true")
	}
	if o.IncludeArchivedNotes {
		v.Set("includeArchivedNotes", "true")
	}
	if o.AncestorNoteID != "" {
		v.Set("ancestorNoteId", o.AncestorNoteID)
	}
	if o.AncestorDepth != "" {
		v.Set("ancestorDepth", o.AncestorDepth)
	}
	if o.OrderBy != "" {
		v.Set("orderBy", o.OrderBy)
	}
	if o.OrderDirection != "" {
		v.Set("orderDirection", o.OrderDirection)
	}
	if o.Limit > 0 {
		v.Set("limit", strconv.Itoa(o.Limit))
	}
	if o.Debug {
		v.Set("debug", "true")
	}
	return v
}

// FindNotes searches for notes matching query and returns the results. The
// query may be plain text or a Trilium search expression. Pass an optional
// SearchOptions to refine the search (its Search field is overwritten by query).
//
//	notes, err := client.FindNotes(ctx, `#todo and note.title *=* "release"`)
func (c *Client) FindNotes(ctx context.Context, query string, opt ...SearchOptions) ([]*Note, error) {
	var o SearchOptions
	if len(opt) > 0 {
		o = opt[0]
	}
	o.Search = query
	notes, _, err := c.Notes.Search(ctx, &o)
	return notes, err
}

// FindByTitle returns the first note whose title exactly matches title. The
// boolean is false (with a nil note and nil error) when no such note exists.
//
// To stay robust against titles containing quote characters, it over-fetches
// with a substring match and filters for an exact title match client-side.
func (c *Client) FindByTitle(ctx context.Context, title string) (*Note, bool, error) {
	quoted, ok := triliumQuote(title)
	if !ok {
		// Title contains all of " ' ` — fall back to scanning by type is not
		// possible without a query, so report it rather than mis-match silently.
		return nil, false, fmt.Errorf("trilium: FindByTitle cannot search title %q (contains every quote character); use FindNotes with a custom expression", title)
	}
	notes, _, err := c.Notes.Search(ctx, &SearchOptions{
		Search: "note.title *=* " + quoted, // substring match; exact-filter below
		Limit:  100,
	})
	if err != nil {
		return nil, false, err
	}
	for _, n := range notes {
		if n.Title == title {
			return n, true, nil
		}
	}
	return nil, false, nil
}

// triliumQuote wraps s in a quote character it does not itself contain, as
// Trilium search expressions expect (they support ", ' and ` and do not honor
// Go/strconv-style backslash escapes). It reports false only if s contains all
// three quote characters.
func triliumQuote(s string) (string, bool) {
	for _, q := range []string{`"`, `'`, "`"} {
		if !strings.Contains(s, q) {
			return q + s + q, true
		}
	}
	return "", false
}

// Note fetches a single note by ID. It is a convenience wrapper over
// Notes.Get that drops the *Response.
func (c *Client) Note(ctx context.Context, noteID string) (*Note, error) {
	note, _, err := c.Notes.Get(ctx, noteID)
	return note, err
}

// Children returns the direct child notes of the given parent, in tree order.
//
// It reads the parent's child IDs and fetches each child, which is correct for
// any parent but issues one request per child; for very large folders prefer a
// scoped Notes.Search with AncestorNoteID + AncestorDepth.
func (c *Client) Children(ctx context.Context, parentNoteID string) ([]*Note, error) {
	parent, _, err := c.Notes.Get(ctx, parentNoteID)
	if err != nil {
		return nil, err
	}
	children := make([]*Note, 0, len(parent.ChildNoteIDs))
	for _, id := range parent.ChildNoteIDs {
		child, _, err := c.Notes.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		children = append(children, child)
	}
	return children, nil
}
