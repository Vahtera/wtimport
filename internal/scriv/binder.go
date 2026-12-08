package scriv

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Options controls what is imported.
type Options struct {
	// OnlyCompile skips items whose "Include in Compile" box is unticked
	// (together with everything below them).
	OnlyCompile bool
	// KeepEmpty keeps empty items even when they have a default title.
	KeepEmpty bool
}

// Node is one entry of the imported manuscript: a folder (chapter) or a text
// document (scene).
type Node struct {
	Title    string
	Folder   bool
	Text     string // scenes only
	Children []*Node
}

// Result is the imported manuscript. Root is the Draft folder itself; its
// Children are the top-level chapters/scenes.
type Result struct {
	Root     *Node
	Author   string // the project's author, as stored by Scrivener
	Warnings []string
}

type project struct {
	Author string `xml:"Author,attr"`
	Binder []item `xml:"Binder>BinderItem"`
}

type item struct {
	UUID     string `xml:"UUID,attr"`
	ID       string `xml:"ID,attr"` // Scrivener 1/2
	Type     string `xml:"Type,attr"`
	Title    string `xml:"Title"`
	Include  string `xml:"MetaData>IncludeInCompile"`
	Children []item `xml:"Children>BinderItem"`
}

// Scrivener's own names for items that were never renamed.
var defaultTitle = regexp.MustCompile(`(?i)^\s*(untitled( (document|folder|text))?|new (folder|text|document))?( \d+)?\s*$`)

// IsDefaultTitle reports whether title is empty or one of Scrivener's own
// names for an item that was never renamed.
func IsDefaultTitle(title string) bool { return defaultTitle.MatchString(title) }

type loader struct {
	dir  string
	opt  Options
	warn []string
}

// Load reads the Draft (manuscript) of the .scriv project in dir.
func Load(dir string, opt Options) (*Result, error) {
	matches, err := filepath.Glob(filepath.Join(dir, "*.scrivx"))
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("no .scrivx file found in %s (is this a .scriv folder?)", dir)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("more than one .scrivx file found in %s", dir)
	}
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		return nil, err
	}
	var p project
	if err := xml.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", matches[0], err)
	}
	draft := findDraft(p.Binder)
	if draft == nil {
		return nil, fmt.Errorf("no DraftFolder found in %s", matches[0])
	}

	l := &loader{dir: dir, opt: opt}
	root := &Node{Title: strings.TrimSpace(draft.Title), Folder: true}
	for i := range draft.Children {
		if n := l.convert(&draft.Children[i]); n != nil {
			root.Children = append(root.Children, n)
		}
	}
	return &Result{Root: root, Author: strings.TrimSpace(p.Author), Warnings: l.warn}, nil
}

func findDraft(items []item) *item {
	for i := range items {
		if items[i].Type == "DraftFolder" {
			return &items[i]
		}
		if d := findDraft(items[i].Children); d != nil {
			return d
		}
	}
	return nil
}

// readText returns the plain text of an item's main document ("" if none).
func (l *loader) readText(it *item) string {
	var candidates []string
	if it.UUID != "" {
		candidates = append(candidates, filepath.Join(l.dir, "Files", "Data", it.UUID, "content.rtf"))
	}
	if it.ID != "" {
		candidates = append(candidates, filepath.Join(l.dir, "Files", "Docs", it.ID+".rtf"))
	}
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err == nil {
			return RTFToText(data)
		}
		if !os.IsNotExist(err) {
			l.warn = append(l.warn, fmt.Sprintf("reading %s: %v", path, err))
		}
	}
	return ""
}

func (l *loader) skipped(it *item) bool {
	return l.opt.OnlyCompile && strings.EqualFold(strings.TrimSpace(it.Include), "No")
}

// descendantText returns the text of the children of it, depth first.
func (l *loader) descendantText(it *item) []string {
	var parts []string
	for i := range it.Children {
		c := &it.Children[i]
		if l.skipped(c) {
			continue
		}
		if c.Type == "Text" {
			if t := l.readText(c); t != "" {
				parts = append(parts, t)
			}
		}
		parts = append(parts, l.descendantText(c)...)
	}
	return parts
}

// convert turns a binder item into a Node, or nil if it is dropped.
func (l *loader) convert(it *item) *Node {
	if l.skipped(it) {
		return nil
	}
	title := strings.TrimSpace(it.Title)
	keepByTitle := l.opt.KeepEmpty || !IsDefaultTitle(title)

	switch it.Type {
	case "Folder":
		n := &Node{Title: title, Folder: true}
		if t := l.readText(it); t != "" {
			l.warn = append(l.warn, fmt.Sprintf("folder %q has its own text; it was not imported", title))
		}
		for i := range it.Children {
			if c := l.convert(&it.Children[i]); c != nil {
				n.Children = append(n.Children, c)
			}
		}
		if len(n.Children) == 0 && !keepByTitle {
			return nil
		}
		return n

	case "Text":
		// A document with sub-documents: its own text followed by theirs.
		parts := []string{}
		if t := l.readText(it); t != "" {
			parts = append(parts, t)
		}
		parts = append(parts, l.descendantText(it)...)
		text := strings.Join(parts, "\n\n")
		if text == "" && !keepByTitle {
			return nil
		}
		return &Node{Title: title, Text: text}

	default:
		l.warn = append(l.warn, fmt.Sprintf("skipped %s item %q (not text)", it.Type, title))
		return nil
	}
}
