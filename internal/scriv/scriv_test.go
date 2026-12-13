package scriv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRTFToText(t *testing.T) {
	in := `{\rtf1\ansi\ansicpg1252{\fonttbl\f0\fswiss Helvetica;}{\colortbl;\red255\green255\blue255;}{\*\expandedcolortbl;;}\pard\f0\fs24 \uc0\u8220 Hello\u8221  she said.\par\pard It\'92s done.\par}`
	want := "\u201CHello\u201D she said.\nIt\u2019s done."
	if got := RTFToText([]byte(in)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRTFSurrogatePair(t *testing.T) {
	in := `{\rtf1\ansi\uc0\u-10179 \u-8704 \par}`
	if got := RTFToText([]byte(in)); got != "\U0001F600" {
		t.Fatalf("got %q", got)
	}
}

func TestRTFEscapesAndFallback(t *testing.T) {
	in := `{\rtf1\ansi caf\'e9 \\ \{x\} \u233?a\par}`
	want := "caf\u00e9 \\ {x} \u00e9a"
	if got := RTFToText([]byte(in)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Quirks seen in a real Scrivener 3 (Mac) project: "\'a0" is a non-breaking
// space, "\" + newline a paragraph end, "\u8232" a Unicode line separator.
func TestRTFScrivenerQuirks(t *testing.T) {
	in := "{\\rtf1\\ansi\\ansicpg1252 One\\'a0\\\n\\uc0\\u8232 It\\'92s Two\\par}"
	want := "One\n\nIt\u2019s Two"
	if got := RTFToText([]byte(in)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRTFStripsScrivenerStyleTags(t *testing.T) {
	in := `{\rtf1\ansi <$Scr_Ps::0>Author's Note: hi <!$Scr_Ps::0>\par Next <$Scr_Cs::12>word<!$Scr_Cs::12>.\par}`
	want := "Author's Note: hi\nNext word."
	if got := RTFToText([]byte(in)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestIsDefaultTitle(t *testing.T) {
	for _, s := range []string{"", "  ", "Untitled", "Untitled Document", "untitled folder", "New Folder", "Untitled Document 2"} {
		if !IsDefaultTitle(s) {
			t.Errorf("%q should be a default title", s)
		}
	}
	for _, s := range []string{"Epilogue", "Chapter 1", "The Old Tome", "Untitled Story"} {
		if IsDefaultTitle(s) {
			t.Errorf("%q should not be a default title", s)
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Test.scrivx"), `<?xml version="1.0" encoding="UTF-8"?>
<ScrivenerProject Version="2.0">
 <Binder>
  <BinderItem UUID="D" Type="DraftFolder"><Title>Manuscript</Title><Children>
   <BinderItem UUID="F1" Type="Folder"><Title>Part One</Title><Children>
    <BinderItem UUID="T1" Type="Text"><Title>Opening</Title></BinderItem>
    <BinderItem UUID="T2" Type="Text"><Title>Untitled Document</Title></BinderItem>
    <BinderItem UUID="F2" Type="Folder"><Title>Untitled Folder</Title></BinderItem>
    <BinderItem UUID="F3" Type="Folder"><Title>Epilogue</Title></BinderItem>
    <BinderItem UUID="T3" Type="Text"><Title>Parent</Title><Children>
     <BinderItem UUID="T4" Type="Text"><Title>Child</Title></BinderItem>
    </Children></BinderItem>
   </Children></BinderItem>
  </Children></BinderItem>
  <BinderItem UUID="R" Type="ResearchFolder"><Title>Research</Title><Children>
   <BinderItem UUID="T9" Type="Text"><Title>Notes</Title></BinderItem>
  </Children></BinderItem>
 </Binder>
</ScrivenerProject>`)
	rtf := func(s string) string { return `{\rtf1\ansi\pard ` + s + `\par}` }
	write(t, filepath.Join(dir, "Files/Data/T1/content.rtf"), rtf("First scene."))
	write(t, filepath.Join(dir, "Files/Data/T3/content.rtf"), rtf("Parent text."))
	write(t, filepath.Join(dir, "Files/Data/T4/content.rtf"), rtf("Child text."))
	write(t, filepath.Join(dir, "Files/Data/T9/content.rtf"), rtf("Research note."))

	res, err := Load(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Root.Children) != 1 {
		t.Fatalf("want 1 top-level chapter, got %d", len(res.Root.Children))
	}
	part := res.Root.Children[0]
	if part.Title != "Part One" || !part.Folder {
		t.Fatalf("unexpected chapter %+v", part)
	}
	// Opening, Epilogue (kept: custom title), Parent. Untitled ones dropped.
	if len(part.Children) != 3 {
		t.Fatalf("want 3 children, got %d: %+v", len(part.Children), part.Children)
	}
	if part.Children[0].Text != "First scene." {
		t.Errorf("scene 0: %q", part.Children[0].Text)
	}
	if !part.Children[1].Folder || part.Children[1].Title != "Epilogue" {
		t.Errorf("child 1: %+v", part.Children[1])
	}
	if part.Children[2].Text != "Parent text.\n\nChild text." {
		t.Errorf("scene 2: %q", part.Children[2].Text)
	}
}
