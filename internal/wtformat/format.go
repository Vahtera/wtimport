// Package wtformat is this tool's own copy of the Wordterm project format, so
// that scriv2wordterm does not depend on Wordterm's source. It mirrors
// Wordterm's internal/project package (format versions 1 and 2) as described in
// Wordterm's README. If Wordterm's format changes, update this file.
package wtformat

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// FormatVersion is the newest format version this package writes.
// Version 1: chapters contain scenes only. Version 2: chapters may contain
// other chapters. A project is written as version 1 until it uses nesting.
const FormatVersion = 2

// MaxDepth is how many chapter levels may be nested.
const MaxDepth = 5

// ---- names ----

var reserved = map[string]bool{"con": true, "prn": true, "aux": true, "nul": true}

func init() {
	for i := '1'; i <= '9'; i++ {
		reserved["com"+string(i)] = true
		reserved["lpt"+string(i)] = true
	}
}

// ValidateName checks that name is safe as a file or directory name on
// Linux, Windows and macOS.
func ValidateName(n string) error {
	switch {
	case n == "" || strings.TrimSpace(n) != n:
		return fmt.Errorf("name %q must not be empty or start/end with spaces", n)
	case n == "." || n == "..":
		return fmt.Errorf("name %q is not allowed", n)
	case utf8.RuneCountInString(n) > 100:
		return fmt.Errorf("name is longer than 100 characters")
	case strings.HasSuffix(n, "."):
		return fmt.Errorf("name %q must not end with a dot", n)
	}
	for _, r := range n {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return fmt.Errorf("name %q contains the character %q, which is not allowed", n, r)
		}
	}
	if reserved[strings.ToLower(strings.SplitN(n, ".", 2)[0])] {
		return fmt.Errorf("name %q is reserved on Windows", n)
	}
	return nil
}

// ---- chapter paths ("Part 1/Chapter 2"; "" is the project itself) ----

func JoinPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "/" + name
}

// Depth is the number of chapter levels in a path ("" = 0).
func Depth(p string) int {
	if p == "" {
		return 0
	}
	return strings.Count(p, "/") + 1
}

// ChapterDir is the folder of the chapter at path ("" = the project folder).
func ChapterDir(root, path string) string { return filepath.Join(root, filepath.FromSlash(path)) }

// SceneRef identifies a scene: Chapter is the chapter's path, Scene the file
// stem inside that chapter's folder.
type SceneRef struct {
	Chapter string `json:"chapter"`
	Scene   string `json:"scene"`
}

func SceneFile(root string, r SceneRef) string {
	return filepath.Join(ChapterDir(root, r.Chapter), r.Scene+".txt")
}

// ---- tree ----

// Node is a chapter (a folder holding Kids) or a scene (a .txt file).
type Node struct {
	IsChapter bool
	Name      string
	File      string // scenes only
	Kids      []Node // chapters only: scenes and sub-chapters, in order
}

func NewScene(name string) Node { return Node{Name: name, File: name} }

// MarshalJSON: a scene is a plain string (Name == File) or {"name","file"};
// a chapter is {"name","children":[...]} (version 2).
func (n Node) MarshalJSON() ([]byte, error) {
	if n.IsChapter {
		kids := n.Kids
		if kids == nil {
			kids = []Node{}
		}
		return json.Marshal(struct {
			Name     string `json:"name"`
			Children []Node `json:"children"`
		}{n.Name, kids})
	}
	if n.File == "" || n.File == n.Name {
		return json.Marshal(n.Name)
	}
	return json.Marshal(struct {
		Name string `json:"name"`
		File string `json:"file"`
	}{n.Name, n.File})
}

func (n *Node) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*n = Node{Name: s, File: s}
		return nil
	}
	var o struct {
		Name     string `json:"name"`
		File     string `json:"file"`
		Children []Node `json:"children"`
		Scenes   []Node `json:"scenes"` // version 1 chapters
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return err
	}
	if o.File != "" {
		*n = Node{Name: o.Name, File: o.File}
		return nil
	}
	*n = Node{IsChapter: true, Name: o.Name, Kids: append(o.Children, o.Scenes...)}
	return nil
}

// Meta is the project metadata (the .json file). Chapters are the top-level
// chapters; scenes can only live inside chapters.
type Meta struct {
	Version    int       `json:"format_version"`
	Name       string    `json:"name"`
	Author     string    `json:"author"`
	AuthorInfo string    `json:"author_info"`
	LastOpened *SceneRef `json:"last_opened_scene,omitempty"`
	Chapters   []Node    `json:"chapters"`
}

func hasNesting(chapters []Node) bool {
	for _, c := range chapters {
		for _, k := range c.Kids {
			if k.IsChapter {
				return true
			}
		}
	}
	return false
}

// MarshalJSON writes the old (version 1) layout while nothing is nested, so
// older Wordterm builds can still open the project, and version 2 otherwise.
func (m Meta) MarshalJSON() ([]byte, error) {
	nested := hasNesting(m.Chapters)
	w := struct {
		Version    int       `json:"format_version"`
		Name       string    `json:"name"`
		Author     string    `json:"author"`
		AuthorInfo string    `json:"author_info"`
		LastOpened *SceneRef `json:"last_opened_scene,omitempty"`
		Chapters   []any     `json:"chapters"`
	}{Version: 1, Name: m.Name, Author: m.Author, AuthorInfo: m.AuthorInfo, LastOpened: m.LastOpened}
	if nested {
		w.Version = 2
	}
	w.Chapters = make([]any, 0, len(m.Chapters))
	for _, c := range m.Chapters {
		if nested {
			w.Chapters = append(w.Chapters, c)
			continue
		}
		scenes := c.Kids
		if scenes == nil {
			scenes = []Node{}
		}
		w.Chapters = append(w.Chapters, struct {
			Name   string `json:"name"`
			Scenes []Node `json:"scenes"`
		}{c.Name, scenes})
	}
	return json.Marshal(w)
}

// Validate checks names, uniqueness (case-insensitively, for Windows and
// macOS filesystems), nesting depth and the format version.
func (m *Meta) Validate() error {
	if m.Version < 1 || m.Version > FormatVersion {
		return fmt.Errorf("unsupported project format version %d (supported: 1-%d)", m.Version, FormatVersion)
	}
	if err := ValidateName(m.Name); err != nil {
		return fmt.Errorf("project name: %w", err)
	}
	return validateKids(m.Chapters, "", true)
}

func validateKids(kids []Node, path string, root bool) error {
	chapters, files := map[string]bool{}, map[string]bool{}
	for _, n := range kids {
		if n.IsChapter {
			if err := ValidateName(n.Name); err != nil {
				return fmt.Errorf("chapter: %w", err)
			}
			p := JoinPath(path, n.Name)
			if Depth(p) > MaxDepth {
				return fmt.Errorf("chapter %q is nested deeper than %d levels", p, MaxDepth)
			}
			if k := strings.ToLower(n.Name); chapters[k] {
				return fmt.Errorf("duplicate chapter %q", p)
			} else {
				chapters[k] = true
			}
			if err := validateKids(n.Kids, p, false); err != nil {
				return err
			}
			continue
		}
		if root {
			return fmt.Errorf("scene %q must be inside a chapter", n.Name)
		}
		if err := ValidateName(n.Name); err != nil {
			return fmt.Errorf("scene in %q: %w", path, err)
		}
		if err := ValidateName(n.File); err != nil {
			return fmt.Errorf("scene file in %q: %w", path, err)
		}
		if k := strings.ToLower(n.File); files[k] {
			return fmt.Errorf("duplicate scene file %q in chapter %q", n.File, path)
		} else {
			files[k] = true
		}
	}
	return nil
}

// WriteMeta writes the project's .json file (name.json) into root.
func WriteMeta(root string, m *Meta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, m.Name+".json"), append(data, '\n'), 0o644)
}

// Check loads the project in root the way Wordterm does: exactly one .json
// file, valid metadata, and every chapter folder and scene file present and
// valid UTF-8. It returns the metadata.
func Check(root string) (*Meta, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			found = append(found, e.Name())
		}
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("expected exactly one .json file, found %d", len(found))
	}
	data, err := os.ReadFile(filepath.Join(root, found[0]))
	if err != nil {
		return nil, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", found[0], err)
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", found[0], err)
	}
	var problems []error
	var walk func(kids []Node, path string)
	walk = func(kids []Node, path string) {
		for _, n := range kids {
			if n.IsChapter {
				p := JoinPath(path, n.Name)
				if st, err := os.Stat(ChapterDir(root, p)); err != nil || !st.IsDir() {
					problems = append(problems, fmt.Errorf("chapter folder missing: %s", p))
					continue
				}
				walk(n.Kids, p)
				continue
			}
			b, err := os.ReadFile(SceneFile(root, SceneRef{Chapter: path, Scene: n.File}))
			switch {
			case err != nil:
				problems = append(problems, fmt.Errorf("scene file missing: %s/%s.txt", path, n.File))
			case !utf8.Valid(b):
				problems = append(problems, fmt.Errorf("%s/%s.txt is not valid UTF-8", path, n.File))
			}
		}
	}
	walk(m.Chapters, "")
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	return &m, nil
}
