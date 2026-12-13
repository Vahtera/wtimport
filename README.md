# wtimport

A small stand-alone tool that imports manuscripts from other formats as new
[Wordterm](https://github.com/Vahtera/wordterm) projects. Run it when you need it; it has no
dependencies and only reads the source, it never changes it. Wordterm itself stays just for writing.

```
wtimport scriv Novel.scriv -o ~/Nextcloud/wordterm     # a Scrivener 3 manuscript
wtimport md Story-Catalogue-v15.md -o /tmp/test        # a Markdown file, by its headings
wtimport md notes.md -dry-run                          # show what would be created, write nothing
```

`wtimport Novel.scriv` and `wtimport notes.md` also work (the source is guessed from the extension).

Flags for every source:

| flag | meaning |
|------|---------|
| `-o DIR` | folder to create the project in (default: current folder) |
| `-name NAME` | project name (default: taken from the source) |
| `-author NAME` | author (default: the author stored in the source, if any) |
| `-dry-run` | only show the chapters and scenes that would be created |

It never overwrites an existing project folder, and removes anything it created if it fails.

## scriv: Scrivener 3 manuscripts

Only the **Manuscript (Draft)** folder is imported, as plain text.

- Folders become chapters, text documents become scenes. Chapters nest up to Wordterm's 5 levels;
  anything deeper is moved up into the level-5 chapter (with a warning).
- Documents loose directly under the Manuscript folder go into a chapter named after it.
- A document that has sub-documents: its text, then theirs, in one scene.
- Items with no title or a Scrivener default title ("Untitled Document" ...) are named
  `Scene1`, `Scene2` / `Chapter1`, ... like Wordterm's own defaults.
- Empty items are skipped unless they have a real title.
- Scrivener style markers such as `<$Scr_Ps::0>` ... `<!$Scr_Ps::0>` are removed (the text between stays).
- Paragraphs are separated by one blank line.

| flag | meaning |
|------|---------|
| `-only-compile` | skip items whose "Include in Compile" box is unticked |
| `-keep-empty` | keep empty items even when they still have a default title |
| `-compact` | one newline between paragraphs instead of a blank line |

Left out: formatting, notes, synopses, labels, status, keywords, research, trash, front matter, and
text that sits on a folder itself (you get a warning).

## md: Markdown files

| heading | becomes |
|---------|---------|
| `# Title` | the project (top folder) |
| `## Title` | a chapter (subfolder) |
| `### Title` | a scene: a `.txt` file named after the heading, holding the text below it |

- Text directly below a `##` heading is stored as a scene called `contents` (first in the chapter),
  whether or not `###` headings follow.
- Text directly below the `#` heading goes into a chapter called `Introduction`, as `contents`.
- Headings of level 4 and deeper, and anything inside code fences, are ordinary text.
- The text is kept exactly as written (Markdown and all). Trailing `---` separators are dropped.
- Names are made file-system safe: words joined with `_`, `*`, quotes and apostrophes dropped,
  other punctuation (`& ( ) , — :` ...) separates words, a leading `1. ` becomes `1.`.
  `Story Catalogue (v15)` -> `Story_Catalogue_v15`;
  `1. Major Works & Long-Form Narratives` -> `1.Major_Works_Long-Form_Narratives`.
  Clashing names get `_2`, `_3`, ...
- More than one `#` heading makes one project per heading. Text before the first heading is not imported.

| flag | meaning |
|------|---------|
| `-strip-citations` | remove source references such as `[4, 6, 215-220]` |

## Build

```
./build.sh --native        # vet + test + build for this machine into dist/
./build.sh                 # all platforms
```

`internal/wtformat` is this tool's own copy of Wordterm's project format (versions 1 and 2), so it
does not depend on Wordterm's source. If Wordterm's format changes, update that package. Licensed
GPL-3.0 like Wordterm, from which that package derives.

Adding a source: write a reader that returns `*tree.Result` (see `internal/tree`), then add a
subcommand in `main.go`. Everything else (names, depth limit, writing, the final load check) is shared.
