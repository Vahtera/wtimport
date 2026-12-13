// Package mdimport reads a Markdown file whose headings describe a manuscript:
//
//	#   project (top folder)
//	##  chapter (subfolder)
//	### scene   (a .txt file named after the heading, holding the text below it)
//
// Text directly below a "##" heading, with no "###" under it, is stored as a
// scene called "contents". Headings of level 4 and deeper are ordinary text.
package mdimport

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Vahtera/wtimport/internal/tree"
)

// Options controls the import.
type Options struct {
	// StripCitations removes source references such as "[4, 6, 215-220]".
	StripCitations bool
}

var (
	headingRe  = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.+?)[ \t]*$`)
	closingRe  = regexp.MustCompile(`[ \t]+#+[ \t]*$`)
	numPrefix  = regexp.MustCompile(`^(\d+(?:\.\d+)*\.)[ \t]+`)
	ruleRe     = regexp.MustCompile(`^(?:-{3,}|\*{3,}|_{3,})$`)
	citationRe = regexp.MustCompile(`[ \t]*\[\d+(?:(?:,[ \t]*|[ \t]*[-–][ \t]*)\d+)*\]`)
)

type section struct {
	level int
	title string
	lines []string
}

// Parse reads Markdown and returns one manuscript per "#" heading. fallback is
// the project title used when "##" or "###" headings come before any "#".
func Parse(src []byte, fallback string, opt Options) ([]*tree.Result, error) {
	if !utf8.Valid(src) {
		return nil, fmt.Errorf("the file is not valid UTF-8")
	}
	text := strings.ReplaceAll(strings.TrimPrefix(string(src), "\uFEFF"), "\r\n", "\n")

	// Split into sections at headings of level 1-3 (outside code fences).
	sections := []*section{{level: 0}}
	inFence, marker := false, ""
	for _, line := range strings.Split(text, "\n") {
		cur := sections[len(sections)-1]
		trimmed := strings.TrimLeft(line, " ")
		if len(line)-len(trimmed) <= 3 && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			if !inFence {
				inFence, marker = true, trimmed[:3]
			} else if strings.HasPrefix(trimmed, marker) {
				inFence = false
			}
			cur.lines = append(cur.lines, line)
			continue
		}
		if !inFence {
			if m := headingRe.FindStringSubmatch(line); m != nil && len(m[1]) <= 3 {
				title := strings.TrimSpace(closingRe.ReplaceAllString(m[2], ""))
				sections = append(sections, &section{level: len(m[1]), title: title})
				continue
			}
		}
		cur.lines = append(cur.lines, line)
	}

	var results []*tree.Result
	var res *tree.Result
	var chapter *tree.Node
	var chapterNames, sceneNames map[string]bool

	newResult := func(title string) {
		res = &tree.Result{KeepLayout: true, Root: &tree.Node{Title: FileName(title), Folder: true}}
		results = append(results, res)
		chapter, chapterNames = nil, map[string]bool{}
	}
	// newChapter starts a chapter; text below its heading becomes the first
	// scene, called "contents".
	newChapter := func(title, text string) {
		chapter = &tree.Node{Title: unique(FileName(title), chapterNames), Folder: true}
		sceneNames = map[string]bool{}
		if text != "" {
			chapter.Children = append(chapter.Children, &tree.Node{Title: unique("contents", sceneNames), Text: text})
		}
		res.Root.Children = append(res.Root.Children, chapter)
	}
	needResult := func(level string) {
		if res == nil {
			newResult(fallback)
			res.Warnings = append(res.Warnings, fmt.Sprintf(
				`a "%s" heading comes before any "#" heading; the file name is used as the project name`, level))
		}
	}

	preface := false
	for _, s := range sections {
		body := cleanBody(s.lines, opt)
		switch s.level {
		case 0:
			preface = body != ""
		case 1:
			newResult(s.title)
			if body != "" {
				newChapter("Introduction", body)
			}
		case 2:
			needResult("##")
			newChapter(s.title, body)
		case 3:
			needResult("###")
			if chapter == nil {
				newChapter("Misc", "")
				res.Warnings = append(res.Warnings,
					`a "###" heading comes before any "##" heading; its scene was put in a chapter called "Misc"`)
			}
			chapter.Children = append(chapter.Children, &tree.Node{Title: unique(FileName(s.title), sceneNames), Text: body})
		}
	}
	if len(results) == 0 {
		return nil, fmt.Errorf(`no headings found: expected "#", "##" and "###" headings`)
	}
	if preface {
		results[0].Warnings = append(results[0].Warnings, "text before the first heading was not imported")
	}
	return results, nil
}

// cleanBody joins the lines of a section and tidies the ends: no leading or
// trailing blank lines, and no trailing horizontal rules (Notebook-style
// "---" separators between sections).
func cleanBody(lines []string, opt Options) string {
	text := strings.Join(lines, "\n")
	if opt.StripCitations {
		text = citationRe.ReplaceAllString(text, "")
	}
	ls := strings.Split(text, "\n")
	for len(ls) > 0 {
		last := strings.TrimSpace(ls[len(ls)-1])
		if last != "" && !ruleRe.MatchString(last) {
			break
		}
		ls = ls[:len(ls)-1]
	}
	for len(ls) > 0 && strings.TrimSpace(ls[0]) == "" {
		ls = ls[1:]
	}
	return strings.Join(ls, "\n")
}

// FileName turns a heading into a name that is safe on common file systems:
// words are joined with underscores, markdown emphasis, quotes and apostrophes
// are dropped, other punctuation separates words, and a leading number such as
// "1. " keeps its dot and loses the space.
//
//	"Story Catalogue (v15)"                   -> "Story_Catalogue_v15"
//	"1. Major Works & Long-Form Narratives"   -> "1.Major_Works_Long-Form_Narratives"
func FileName(title string) string {
	t := numPrefix.ReplaceAllString(strings.TrimSpace(title), "$1")
	var b strings.Builder
	pendingSep := false
	for _, r := range t {
		switch {
		case r == '*' || r == '`' || r == '\'' || r == '"' || r == '’' || r == '‘' || r == '“' || r == '”':
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '.' || r == '_':
			if pendingSep && b.Len() > 0 {
				b.WriteByte('_')
			}
			pendingSep = false
			b.WriteRune(r)
		default:
			pendingSep = true
		}
	}
	name := strings.Trim(b.String(), "_.-")
	if r := []rune(name); len(r) > 100 {
		name = strings.Trim(string(r[:100]), "_.-")
	}
	if name == "" {
		return "Untitled"
	}
	return name
}

// unique returns name, or name_2, name_3, ... so that it is not yet in used
// (compared case-insensitively), and records it.
func unique(name string, used map[string]bool) string {
	cand := name
	for i := 2; used[strings.ToLower(cand)]; i++ {
		suffix := fmt.Sprintf("_%d", i)
		base := name
		if r := []rune(base); len(r) > 100-len(suffix) {
			base = string(r[:100-len(suffix)])
		}
		cand = base + suffix
	}
	used[strings.ToLower(cand)] = true
	return cand
}
