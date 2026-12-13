package importer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Vahtera/wtimport/internal/tree"
	"github.com/Vahtera/wtimport/internal/wtformat"
)

func TestSanitizeAndUnique(t *testing.T) {
	cases := map[string]string{
		`Why? "Now": a/b`: "Why Now- a-b",
		"  spaced   out ": "spaced out",
		"Ends with dot.":  "Ends with dot",
		"Aux":             "Aux_",
		"":                "X",
		"...":             "X",
	}
	for in, want := range cases {
		if got := sanitizeName(in, "X"); got != want {
			t.Errorf("sanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
	used := map[string]bool{}
	a, b, c := uniqueName("Intro", used), uniqueName("intro", used), uniqueName("INTRO", used)
	if a != "Intro" || b != "intro 2" || c != "INTRO 3" {
		t.Errorf("uniqueName gave %q %q %q", a, b, c)
	}
}

func TestFormatScene(t *testing.T) {
	in := "One  \n\n\nTwo\n   \nThree\n"
	if got, want := formatScene(in, false), "One\n\nTwo\n\nThree\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := formatScene(in, true), "One\nTwo\nThree\n"; got != want {
		t.Errorf("compact: got %q, want %q", got, want)
	}
	if got := formatScene("\n \n", false); got != "" {
		t.Errorf("empty scene: got %q", got)
	}
}

func scene(title, text string) *tree.Node { return &tree.Node{Title: title, Text: text} }

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWriteNested(t *testing.T) {
	// L1 > L2 > L3 > L4 > L5 > L6 > Deep: one level too deep for Wordterm.
	deep := &tree.Node{Title: "L6", Folder: true, Children: []*tree.Node{scene("Deep", "deep text")}}
	for i := 5; i >= 1; i-- {
		deep = &tree.Node{Title: fmt.Sprintf("L%d", i), Folder: true, Children: []*tree.Node{deep}}
	}
	res := &tree.Result{Root: &tree.Node{Title: "Manuscript", Folder: true, Children: []*tree.Node{
		scene("Prologue", "A\nB"),
		{Title: "Part: One", Folder: true, Children: []*tree.Node{
			scene("Intro", "first"),
			scene("intro", "second"),
			{Title: "Empty custom", Folder: true},
		}},
		deep,
		scene("Epilogue", "the end"),
	}}}

	rep, err := Write(res, t.TempDir(), Options{Name: "Novel", Author: "Me"})
	if err != nil {
		t.Fatal(err)
	}
	m, err := wtformat.Check(rep.Dir) // the format check Wordterm itself applies
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range m.Chapters {
		names = append(names, c.Name)
	}
	want := []string{"Manuscript", "Part- One", "L1", "Manuscript 2"}
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("top-level chapters %v, want %v", names, want)
	}
	if m.Author != "Me" || m.LastOpened == nil || m.LastOpened.Scene != "Prologue" {
		t.Errorf("meta: %+v", m)
	}
	if got := readFile(t, rep.Dir, "Manuscript/Prologue.txt"); got != "A\n\nB\n" {
		t.Errorf("Prologue: %q", got)
	}
	if got := readFile(t, rep.Dir, "Part- One/intro 2.txt"); got != "second\n" {
		t.Errorf("clashing scene: %q", got)
	}
	if got := readFile(t, rep.Dir, "L1/L2/L3/L4/L5/Deep.txt"); got != "deep text\n" {
		t.Errorf("hoisted scene: %q", got)
	}
	if _, err := os.Stat(filepath.Join(rep.Dir, "Part- One", "Empty custom")); err != nil {
		t.Errorf("empty custom chapter folder missing: %v", err)
	}
	if !strings.Contains(readFile(t, rep.Dir, "Novel.json"), `"format_version": 2`) {
		t.Error("nested project should be written as format version 2")
	}
	if len(rep.Warnings) != 1 {
		t.Errorf("want 1 warning (too deep), got %v", rep.Warnings)
	}
	if rep.Scenes != 5 {
		t.Errorf("scenes = %d, want 5", rep.Scenes)
	}
}

func TestWriteFlatNamesAndVersion1(t *testing.T) {
	res := &tree.Result{Root: &tree.Node{Title: "Manuscript", Folder: true, Children: []*tree.Node{
		scene("", "title page"), // loose document, no title
		{Title: "The Old Tome", Folder: true, Children: []*tree.Node{scene("", "one")}},
		{Title: "Untitled Folder", Folder: true, Children: []*tree.Node{
			scene("Untitled Document", "two"), scene("", "three"),
		}},
	}}}
	rep, err := Write(res, t.TempDir(), Options{Name: "A-YA-KA"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wtformat.Check(rep.Dir); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"Manuscript/Scene1.txt", "The Old Tome/Scene1.txt", "Chapter3/Scene1.txt", "Chapter3/Scene2.txt",
	} {
		if _, err := os.Stat(filepath.Join(rep.Dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	js := readFile(t, rep.Dir, "A-YA-KA.json")
	if !strings.Contains(js, `"format_version": 1`) || !strings.Contains(js, `"scenes"`) {
		t.Errorf("flat project should use the version 1 layout:\n%s", js)
	}
}

func TestWriteKeepLayout(t *testing.T) {
	res := &tree.Result{KeepLayout: true, Root: &tree.Node{Title: "Cat", Folder: true, Children: []*tree.Node{
		{Title: "Ch", Folder: true, Children: []*tree.Node{
			scene("S", "* one  \n* two\n\n\nthree\n\n"),
		}},
	}}}
	rep, err := Write(res, t.TempDir(), Options{Name: "Cat"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, rep.Dir, "Ch/S.txt"), "* one\n* two\n\n\nthree\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPreviewAndRefusals(t *testing.T) {
	res := &tree.Result{Root: &tree.Node{Title: "Manuscript", Folder: true, Children: []*tree.Node{
		{Title: "Ch", Folder: true, Children: []*tree.Node{scene("S", "a b c")}},
	}}}
	rep, err := Preview(res, Options{Name: "X"})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Chapters != 1 || rep.Scenes != 1 || rep.Words != 3 || len(rep.Outline) != 2 {
		t.Errorf("preview: %+v", rep)
	}

	parent := t.TempDir()
	if _, err := Write(res, parent, Options{Name: "X"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(res, parent, Options{Name: "X"}); err == nil {
		t.Error("second Write into an existing project folder should fail")
	}
	if _, err := os.Stat(filepath.Join(parent, "X", "X.json")); err != nil {
		t.Error("the existing project must be left untouched after a refused Write")
	}

	empty := &tree.Result{Root: &tree.Node{Title: "Manuscript", Folder: true}}
	if _, err := Write(empty, parent, Options{Name: "Empty"}); err == nil {
		t.Error("an empty manuscript should be refused")
	}
	if _, err := os.Stat(filepath.Join(parent, "Empty")); err == nil {
		t.Error("a failed Write must not leave a folder behind")
	}
}
