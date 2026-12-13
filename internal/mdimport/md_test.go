package mdimport

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Vahtera/wtimport/internal/tree"
)

func TestFileName(t *testing.T) {
	cases := map[string]string{
		"Story Catalogue (v14)":                   "Story_Catalogue_v14",
		"1. Major Works & Long-Form Narratives":   "1.Major_Works_Long-Form_Narratives",
		"Hello me, it\u2019s me again":            "Hello_me_its_me_again",
		"Chiisana Hane (Little Wing)":             "Chiisana_Hane_Little_Wing",
		"Melody (formerly *Escapism*)":            "Melody_formerly_Escapism",
		"Mass Effect \u2014 Aftermath & Headcanon": "Mass_Effect_Aftermath_Headcanon",
		"Loose Collection (*Snippets.txt*)":       "Loose_Collection_Snippets.txt",
		"STT (Part 1, Part 2, Part 3)":            "STT_Part_1_Part_2_Part_3",
		"Unit-0":                                  "Unit-0",
		"!!!":                                     "Untitled",
	}
	for in, want := range cases {
		if got := FileName(in); got != want {
			t.Errorf("FileName(%q) = %q, want %q", in, got, want)
		}
	}
}

const sample = "before the title\n" +
	"# Story Catalogue (v15)\n\nAn evolving index.\n\n---\n\n" +
	"## 1. Major Works & Long-Form Narratives\n\n" +
	"### I Remember Yuu\n* **Status:** x [4, 6]\n* second\n\n---\n\n" +
	"### Family Life\ntext\n\n" +
	"## 3. Main Collection & Short Snippets\n\n1. **Angels**: a [1, 1-8].\n\n---\n\n" +
	"## 4. Mixed\n\nintro text\n\n### Contents\nlater\n\n### Intro\none\n\n### intro\ntwo\n\n" +
	"## 6. Fanworks\n\n### Mass Effect \u2014 Aftermath\nbody\n```\n# not a heading\n```\n#### deeper\nmore\n"

func names(nodes []*tree.Node) string {
	var n []string
	for _, c := range nodes {
		n = append(n, c.Title)
	}
	return strings.Join(n, "|")
}

func TestParse(t *testing.T) {
	results, err := Parse([]byte(sample), "file", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("want 1 project, got %d", len(results))
	}
	r := results[0]
	if !r.KeepLayout || r.Root.Title != "Story_Catalogue_v15" {
		t.Fatalf("root: %+v", r.Root)
	}
	if got, want := names(r.Root.Children),
		"Introduction|1.Major_Works_Long-Form_Narratives|3.Main_Collection_Short_Snippets|4.Mixed|6.Fanworks"; got != want {
		t.Fatalf("chapters %q, want %q", got, want)
	}
	intro, major, main3, mixed, fan := r.Root.Children[0], r.Root.Children[1], r.Root.Children[2], r.Root.Children[3], r.Root.Children[4]

	if got := names(intro.Children); got != "contents" || intro.Children[0].Text != "An evolving index." {
		t.Errorf("introduction: %q %q", got, intro.Children[0].Text)
	}
	if got := names(major.Children); got != "I_Remember_Yuu|Family_Life" {
		t.Errorf("scenes of chapter 1: %q", got)
	}
	if got, want := major.Children[0].Text, "* **Status:** x [4, 6]\n* second"; got != want {
		t.Errorf("scene text %q, want %q", got, want)
	}
	if got := names(main3.Children); got != "contents" || main3.Children[0].Text != "1. **Angels**: a [1, 1-8]." {
		t.Errorf("chapter without ### headings: %q %q", got, main3.Children[0].Text)
	}
	if got := names(mixed.Children); got != "contents|Contents_2|Intro|intro_2" {
		t.Errorf("clashing names: %q", got)
	}
	if got := names(fan.Children); got != "Mass_Effect_Aftermath" {
		t.Errorf("fan scenes: %q", got)
	}
	if got, want := fan.Children[0].Text, "body\n```\n# not a heading\n```\n#### deeper\nmore"; got != want {
		t.Errorf("fenced block and deeper heading should stay text: %q", got)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "before the first heading") {
		t.Errorf("warnings: %v", r.Warnings)
	}
}

func TestParseStripCitations(t *testing.T) {
	results, err := Parse([]byte("# P\n## C\n### S\nx [4, 6, 215-220] y [1]\n"), "f", Options{StripCitations: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := results[0].Root.Children[0].Children[0].Text; got != "x y" {
		t.Errorf("got %q", got)
	}
}

func TestParseOddStructure(t *testing.T) {
	// Two "#" projects, and "###" headings with no "##" above them.
	results, err := Parse([]byte("# One\n### a\nx\n# Two\n## c\n### b\ny\n"), "f", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Root.Title != "One" || results[1].Root.Title != "Two" {
		t.Fatalf("projects: %v", fmt.Sprint(len(results)))
	}
	if got := names(results[0].Root.Children); got != "Misc" || len(results[0].Warnings) != 1 {
		t.Errorf("first project: %q, warnings %v", got, results[0].Warnings)
	}

	// Headings with no "#" at all use the fallback title.
	results, err = Parse([]byte("## c\n### b\ny\n"), "My Notes", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Root.Title != "My_Notes" || len(results[0].Warnings) != 1 {
		t.Errorf("fallback project: %q %v", results[0].Root.Title, results[0].Warnings)
	}

	if _, err := Parse([]byte("just text, no headings\n"), "f", Options{}); err == nil {
		t.Error("a file without headings should be refused")
	}
}
