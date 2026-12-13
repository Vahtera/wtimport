// Package tree is the source-neutral description of a manuscript that the
// readers (Scrivener, Markdown, ...) produce and the importer writes out as a
// Wordterm project.
package tree

import "regexp"

// Node is one entry of the manuscript: a folder (chapter) or a text document
// (scene).
type Node struct {
	Title    string
	Folder   bool
	Text     string // scenes only
	Children []*Node
}

// Result is one manuscript to import. Root is the top folder; its Children are
// the top-level chapters (or loose scenes).
type Result struct {
	Root     *Node
	Author   string // author, when the source stores one
	Warnings []string

	// KeepLayout says that scene text is already laid out the way it should be
	// stored (Markdown, say) and must not be re-flowed into paragraphs.
	KeepLayout bool
}

// Scrivener's own names for items that were never renamed.
var defaultTitle = regexp.MustCompile(`(?i)^\s*(untitled( (document|folder|text))?|new (folder|text|document))?( \d+)?\s*$`)

// IsDefaultTitle reports whether title is empty or a default name such as
// "Untitled Document".
func IsDefaultTitle(title string) bool { return defaultTitle.MatchString(title) }
