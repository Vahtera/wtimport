// Package importer turns an imported Scrivener manuscript into a Wordterm
// project.
package importer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Vahtera/wtimport/internal/tree"
	"github.com/Vahtera/wtimport/internal/wtformat"
)

// Options controls the Wordterm project that is created.
type Options struct {
	Name    string // project name (becomes the folder and .json name)
	Author  string
	Compact bool // one newline between paragraphs instead of a blank line
}

// Report describes what Write created (or, for Preview, would create).
type Report struct {
	Dir      string   // Write only
	Outline  []string // chapters and scenes, indented by depth
	Chapters int
	Scenes   int
	Words    int
	Warnings []string
}

type builder struct {
	root       string // project folder; "" when previewing
	write      bool
	keepLayout bool // scene text is stored as given, not re-flowed
	opt        Options
	warn     []string
	outline  []string
	first    *wtformat.SceneRef
	chapters int
	scenes   int
	words    int
}

// Preview works out what Write would create, without touching the disk.
func Preview(res *tree.Result, opt Options) (*Report, error) {
	b := &builder{opt: opt}
	chapters, err := b.build(res)
	if err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		return nil, errors.New("nothing to import: the manuscript has no text")
	}
	return b.report(res, ""), nil
}

// Write creates the Wordterm project parent/<name> from the imported
// manuscript. It refuses to touch an existing folder and removes everything
// it created if anything fails.
func Write(res *tree.Result, parent string, opt Options) (rep *Report, err error) {
	name := sanitizeName(opt.Name, "Imported")
	if err := wtformat.ValidateName(name); err != nil {
		return nil, err
	}
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("destination %q is not an existing directory", parent)
	}
	dir := filepath.Join(parent, name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		if os.IsExist(err) {
			return nil, fmt.Errorf("%s already exists; not overwriting", dir)
		}
		return nil, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()

	opt.Name = name
	b := &builder{root: dir, write: true, opt: opt}
	chapters, err := b.build(res)
	if err != nil {
		return nil, err
	}
	if len(chapters) == 0 {
		return nil, errors.New("nothing to import: the manuscript has no text")
	}

	meta := &wtformat.Meta{
		Version: wtformat.FormatVersion, Name: name, Author: opt.Author,
		LastOpened: b.first, Chapters: chapters,
	}
	if err = meta.Validate(); err != nil {
		return nil, fmt.Errorf("internal error, generated project is invalid: %w", err)
	}
	if err = wtformat.WriteMeta(dir, meta); err != nil {
		return nil, err
	}
	if _, err = wtformat.Check(dir); err != nil {
		return nil, fmt.Errorf("internal error, written project does not load: %w", err)
	}
	return b.report(res, dir), nil
}

func (b *builder) report(res *tree.Result, dir string) *Report {
	warnings := append(append([]string{}, res.Warnings...), b.warn...)
	return &Report{Dir: dir, Outline: b.outline, Chapters: b.chapters, Scenes: b.scenes, Words: b.words, Warnings: warnings}
}

// build creates the top-level chapters. Wordterm allows scenes only inside
// chapters, so each run of loose documents directly under the Draft folder is
// gathered into a chapter named after the Draft folder.
func (b *builder) build(res *tree.Result) ([]wtformat.Node, error) {
	b.keepLayout = res.KeepLayout
	rootTitle := "Manuscript"
	if t := strings.TrimSpace(res.Root.Title); t != "" {
		rootTitle = t
	}
	var out []wtformat.Node
	used := map[string]bool{}
	var loose []*tree.Node
	runs := 0

	flush := func() error {
		if len(loose) == 0 {
			return nil
		}
		runs++
		title := rootTitle
		if runs > 1 {
			title = fmt.Sprintf("%s %d", rootTitle, runs)
		}
		ch := wtformat.Node{IsChapter: true, Name: uniqueName(sanitizeName(title, "Manuscript"), used)}
		if err := b.fill(&ch, loose, ch.Name); err != nil {
			return err
		}
		out = append(out, ch)
		loose = nil
		return nil
	}

	for _, n := range res.Root.Children {
		if !n.Folder {
			loose = append(loose, n)
			continue
		}
		if err := flush(); err != nil {
			return nil, err
		}
		title := n.Title
		if tree.IsDefaultTitle(title) {
			title = fmt.Sprintf("Chapter%d", len(out)+1)
		}
		ch := wtformat.Node{IsChapter: true, Name: uniqueName(sanitizeName(title, "Chapter"), used)}
		if err := b.fill(&ch, n.Children, ch.Name); err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return out, nil
}

// fill creates the folder of the chapter at path and adds kids to ch.
func (b *builder) fill(ch *wtformat.Node, kids []*tree.Node, path string) error {
	if b.write {
		if err := os.MkdirAll(wtformat.ChapterDir(b.root, path), 0o755); err != nil {
			return err
		}
	}
	b.chapters++
	b.outline = append(b.outline, strings.Repeat("  ", wtformat.Depth(path)-1)+"["+ch.Name+"]")
	return b.addKids(ch, kids, path, map[string]bool{}, map[string]bool{})
}

func countKinds(kids []wtformat.Node) (chapters, scenes int) {
	for _, k := range kids {
		if k.IsChapter {
			chapters++
		} else {
			scenes++
		}
	}
	return
}

func (b *builder) addKids(ch *wtformat.Node, kids []*tree.Node, path string, chapters, files map[string]bool) error {
	for _, k := range kids {
		nCh, nSc := countKinds(ch.Kids)
		if k.Folder {
			if wtformat.Depth(path) >= wtformat.MaxDepth {
				b.warn = append(b.warn, fmt.Sprintf(
					"folder %q is nested deeper than %d levels; its scenes were moved up into chapter %q",
					k.Title, wtformat.MaxDepth, path))
				if err := b.addKids(ch, k.Children, path, chapters, files); err != nil {
					return err
				}
				continue
			}
			title := k.Title
			if tree.IsDefaultTitle(title) {
				title = fmt.Sprintf("Chapter%d", nCh+1)
			}
			sub := wtformat.Node{IsChapter: true, Name: uniqueName(sanitizeName(title, "Chapter"), chapters)}
			if err := b.fill(&sub, k.Children, wtformat.JoinPath(path, sub.Name)); err != nil {
				return err
			}
			ch.Kids = append(ch.Kids, sub)
			continue
		}

		title := k.Title
		if tree.IsDefaultTitle(title) {
			title = fmt.Sprintf("Scene%d", nSc+1)
		}
		name := uniqueName(sanitizeName(title, "Scene"), files)
		var text string
		if b.keepLayout {
			text = formatVerbatim(k.Text)
		} else {
			text = formatScene(k.Text, b.opt.Compact)
		}
		ref := wtformat.SceneRef{Chapter: path, Scene: name}
		if b.write {
			if err := os.WriteFile(wtformat.SceneFile(b.root, ref), []byte(text), 0o644); err != nil {
				return err
			}
		}
		if b.first == nil {
			r := ref
			b.first = &r
		}
		words := len(strings.Fields(text))
		b.scenes++
		b.words += words
		b.outline = append(b.outline, fmt.Sprintf("%s%s (%d words)", strings.Repeat("  ", wtformat.Depth(path)), name, words))
		ch.Kids = append(ch.Kids, wtformat.NewScene(name))
	}
	return nil
}

// formatScene normalises a scene for Wordterm: valid UTF-8, no trailing
// spaces, empty lines dropped, paragraphs separated by one blank line (or just
// a newline when compact), and a final newline.
func formatScene(text string, compact bool) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\r\n", "\n"), "\uFFFD")
	var paras []string
	for _, line := range strings.Split(text, "\n") {
		if l := strings.TrimRight(line, " \t"); l != "" {
			paras = append(paras, l)
		}
	}
	if len(paras) == 0 {
		return ""
	}
	sep := "\n\n"
	if compact {
		sep = "\n"
	}
	return strings.Join(paras, sep) + "\n"
}

// formatVerbatim keeps the text as written (Markdown lists, blank lines and
// all) and only tidies it: valid UTF-8, no trailing spaces, no blank lines at
// the ends, and a final newline.
func formatVerbatim(text string) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\r\n", "\n"), "\uFFFD")
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	text = strings.Trim(strings.Join(lines, "\n"), "\n")
	if text == "" {
		return ""
	}
	return text + "\n"
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// sanitizeName turns a Scrivener title into a name Wordterm accepts as a
// file/folder name on Linux, Windows and macOS.
func sanitizeName(s, fallback string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 32 || r == 0x7f:
			b.WriteRune(' ')
		case r == '/' || r == '\\' || r == ':':
			b.WriteRune('-')
		case strings.ContainsRune(`"<>|?*`, r):
			// dropped
		default:
			b.WriteRune(r)
		}
	}
	name := strings.Join(strings.Fields(b.String()), " ")
	name = strings.TrimRight(truncateRunes(name, 100), " .")
	if name == "" {
		return fallback
	}
	if wtformat.ValidateName(name) != nil {
		name += "_" // e.g. a reserved Windows name such as "Aux"
		if wtformat.ValidateName(name) != nil {
			return fallback
		}
	}
	return name
}

// uniqueName returns name, or name with " 2", " 3"... appended, so that it is
// not yet in used (compared case-insensitively), and records it.
func uniqueName(name string, used map[string]bool) string {
	cand := name
	for i := 2; used[strings.ToLower(cand)]; i++ {
		suffix := fmt.Sprintf(" %d", i)
		cand = strings.TrimRight(truncateRunes(name, 100-len(suffix)), " .") + suffix
	}
	used[strings.ToLower(cand)] = true
	return cand
}
