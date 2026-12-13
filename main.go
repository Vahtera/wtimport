// wtimport imports manuscripts from other formats as new Wordterm projects.
// It is a separate program that you run only when needed.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Vahtera/wtimport/internal/importer"
	"github.com/Vahtera/wtimport/internal/mdimport"
	"github.com/Vahtera/wtimport/internal/scriv"
	"github.com/Vahtera/wtimport/internal/tree"
)

var version = "dev" // set with -ldflags "-X main.version=1.2.3"

const usage = `wtimport - import manuscripts as new Wordterm projects

usage:
  wtimport scriv <Project.scriv> [flags]    import a Scrivener 3 manuscript
  wtimport md <file.md> [flags]             import a Markdown file by its headings
  wtimport -version

Flags for every source:
  -o DIR           folder to create the project in (default: current folder)
  -name NAME       project name (default: from the source)
  -author NAME     author (default: from the source, if it has one)
  -dry-run         only show the chapters and scenes that would be created

scriv: imports only the Manuscript (Draft) folder, as plain text. Folders become
chapters (nested up to Wordterm's 5 levels), text documents become scenes.
Formatting, notes, synopses, research and trash are left out.
  -only-compile    skip items whose "Include in Compile" box is unticked
  -keep-empty      keep empty items even when they still have a default title
  -compact         one newline between paragraphs instead of a blank line

md: "#" is the project, "##" a chapter (folder), "###" a scene (a .txt file
named after the heading, holding the text below it). Text directly below a "##"
heading is stored as a scene called "contents". Names are made file-system safe
(for example "1. Major Works & Long-Form" becomes "1.Major_Works_Long-Form").
  -strip-citations remove source references such as [4, 6, 215-220]

The shorthand "wtimport Novel.scriv" or "wtimport notes.md" also works.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "wtimport:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("no source given")
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-h", "-help", "--help", "help":
		fmt.Print(usage)
		return nil
	case "-version", "--version", "version":
		fmt.Println("wtimport", version)
		return nil
	case "scriv":
		return runScriv(rest)
	case "md":
		return runMD(rest)
	}
	switch strings.ToLower(filepath.Ext(filepath.Clean(cmd))) {
	case ".scriv":
		return runScriv(args)
	case ".md", ".markdown":
		return runMD(args)
	}
	return fmt.Errorf("unknown source %q (expected scriv or md)", cmd)
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// common holds the flags every source has.
type common struct {
	out, name, author string
	dryRun            bool
}

func newFlags(kind string, c *common) *flag.FlagSet {
	fs := flag.NewFlagSet("wtimport "+kind, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	fs.StringVar(&c.out, "o", ".", "folder to create the project in")
	fs.StringVar(&c.name, "name", "", "project name")
	fs.StringVar(&c.author, "author", "", "author name")
	fs.BoolVar(&c.dryRun, "dry-run", false, "only show the structure")
	return fs
}

// parse accepts the flags before or after the single input path.
func parse(fs *flag.FlagSet, args []string) (string, error) {
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return "", errors.New("no input given")
	}
	input := rest[0]
	if err := fs.Parse(rest[1:]); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		return "", fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return input, nil
}

func helpIsFine(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

// stem is a file name without its folder and extension.
func stem(path string) string {
	base := filepath.Base(filepath.Clean(path))
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func runScriv(args []string) error {
	var c common
	fs := newFlags("scriv", &c)
	onlyCompile := fs.Bool("only-compile", false, "skip items not included in compile")
	keepEmpty := fs.Bool("keep-empty", false, "keep empty items with default titles")
	compact := fs.Bool("compact", false, "single newline between paragraphs")
	src, err := parse(fs, args)
	if err != nil {
		return helpIsFine(err)
	}
	res, err := scriv.Load(src, scriv.Options{OnlyCompile: *onlyCompile, KeepEmpty: *keepEmpty})
	if err != nil {
		return err
	}
	return emit(c, []job{{res: res, name: firstNonEmpty(c.name, stem(src))}}, *compact)
}

func runMD(args []string) error {
	var c common
	fs := newFlags("md", &c)
	strip := fs.Bool("strip-citations", false, "remove source references like [4, 6, 215-220]")
	src, err := parse(fs, args)
	if err != nil {
		return helpIsFine(err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	results, err := mdimport.Parse(data, stem(src), mdimport.Options{StripCitations: *strip})
	if err != nil {
		return err
	}
	if len(results) > 1 && c.name != "" {
		return fmt.Errorf("the file has %d top-level \"#\" headings, so -name cannot be used", len(results))
	}
	var jobs []job
	for _, r := range results {
		jobs = append(jobs, job{res: r, name: firstNonEmpty(c.name, r.Root.Title)})
	}
	return emit(c, jobs, false)
}

type job struct {
	res  *tree.Result
	name string
}

// emit previews or writes each manuscript.
func emit(c common, jobs []job, compact bool) error {
	if !c.dryRun {
		if err := os.MkdirAll(c.out, 0o755); err != nil {
			return err
		}
	}
	for _, j := range jobs {
		opt := importer.Options{Name: j.name, Author: firstNonEmpty(c.author, j.res.Author), Compact: compact}
		if c.dryRun {
			rep, err := importer.Preview(j.res, opt)
			if err != nil {
				return err
			}
			if len(jobs) > 1 {
				fmt.Printf("== %s ==\n", j.name)
			}
			for _, l := range rep.Outline {
				fmt.Println(l)
			}
			printWarnings(rep)
			fmt.Printf("Would import %d chapters, %d scenes, %d words (dry run, nothing written)\n",
				rep.Chapters, rep.Scenes, rep.Words)
			continue
		}
		rep, err := importer.Write(j.res, c.out, opt)
		if err != nil {
			return err
		}
		printWarnings(rep)
		fmt.Printf("Imported %d chapters, %d scenes, %d words into %s\n", rep.Chapters, rep.Scenes, rep.Words, rep.Dir)
	}
	return nil
}

func printWarnings(rep *importer.Report) {
	for _, w := range rep.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
}
