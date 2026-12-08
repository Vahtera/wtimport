// scriv2wordterm imports the manuscript of a Scrivener 3 project as a new
// Wordterm project. Story text only: formatting, notes and research are left out.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Vahtera/scriv2wordterm/internal/importer"
	"github.com/Vahtera/scriv2wordterm/internal/scriv"
)

var version = "dev" // set with -ldflags "-X main.version=1.2.3"

const usage = `scriv2wordterm - import a Scrivener 3 manuscript as a Wordterm project

usage:
  scriv2wordterm <Project.scriv> [flags]

Only the Manuscript (Draft) folder is imported, as plain text: Scrivener
folders become chapters (nested up to Wordterm's 5 levels), text documents
become scenes. Formatting, notes, synopses, research and trash are left out.

flags:
  -o DIR           folder to create the project in (default: current folder)
  -name NAME       project name (default: the .scriv folder's name)
  -author NAME     author (default: the author stored in the Scrivener project)
  -dry-run         only show the chapters and scenes that would be created
  -only-compile    skip items whose "Include in Compile" box is unticked
  -keep-empty      keep empty items even when they still have a default title
  -compact         one newline between paragraphs instead of a blank line
  -version         print the version
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "scriv2wordterm:", err)
		os.Exit(1)
	}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func run(args []string) error {
	fs := flag.NewFlagSet("scriv2wordterm", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	out := fs.String("o", ".", "folder to create the project in")
	name := fs.String("name", "", "project name")
	author := fs.String("author", "", "author name")
	dryRun := fs.Bool("dry-run", false, "only show the structure")
	onlyCompile := fs.Bool("only-compile", false, "skip items not included in compile")
	keepEmpty := fs.Bool("keep-empty", false, "keep empty items with default titles")
	compact := fs.Bool("compact", false, "single newline between paragraphs")
	showVersion := fs.Bool("version", false, "print the version")

	// Flags may come before or after the project path.
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *showVersion {
		fmt.Println("scriv2wordterm", version)
		return nil
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return errors.New("no Scrivener project given")
	}
	src := rest[0]
	if err := fs.Parse(rest[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	res, err := scriv.Load(src, scriv.Options{OnlyCompile: *onlyCompile, KeepEmpty: *keepEmpty})
	if err != nil {
		return err
	}

	base := filepath.Base(filepath.Clean(src))
	if strings.EqualFold(filepath.Ext(base), ".scriv") {
		base = base[:len(base)-len(".scriv")]
	}
	opt := importer.Options{
		Name:    firstNonEmpty(*name, base),
		Author:  firstNonEmpty(*author, res.Author),
		Compact: *compact,
	}

	if *dryRun {
		rep, err := importer.Preview(res, opt)
		if err != nil {
			return err
		}
		for _, l := range rep.Outline {
			fmt.Println(l)
		}
		printWarnings(rep)
		fmt.Printf("Would import %d chapters, %d scenes, %d words (dry run, nothing written)\n",
			rep.Chapters, rep.Scenes, rep.Words)
		return nil
	}

	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	rep, err := importer.Write(res, *out, opt)
	if err != nil {
		return err
	}
	printWarnings(rep)
	fmt.Printf("Imported %d chapters, %d scenes, %d words into %s\n", rep.Chapters, rep.Scenes, rep.Words, rep.Dir)
	return nil
}

func printWarnings(rep *importer.Report) {
	for _, w := range rep.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
}
