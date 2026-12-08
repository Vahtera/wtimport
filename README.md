# scriv2wordterm

A small stand-alone tool that imports the **manuscript of a Scrivener 3 project** as a new
[Wordterm](https://github.com/Vahtera/wordterm) project. Run it once when you need it; it has
no dependencies and does not touch the Scrivener project (it only reads it).

```
scriv2wordterm Novel.scriv                      # creates ./Novel (a Wordterm project)
scriv2wordterm Novel.scriv -o ~/Nextcloud/wordterm -author "Anna Vahtera"
scriv2wordterm Novel.scriv -dry-run             # show what would be created, write nothing
```

| flag | meaning |
|------|---------|
| `-o DIR` | folder to create the project in (default: current folder) |
| `-name NAME` | project name (default: the `.scriv` folder's name) |
| `-author NAME` | author (default: the author stored in the Scrivener project) |
| `-dry-run` | only show the chapters and scenes that would be created |
| `-only-compile` | skip items whose "Include in Compile" box is unticked |
| `-keep-empty` | keep empty items even when they still have a default title |
| `-compact` | one newline between paragraphs instead of a blank line |

## What is imported

Only the **Manuscript (Draft)** folder, as plain text.

- Folders become chapters, text documents become scenes. Chapters nest up to Wordterm's 5 levels;
  anything deeper is moved up into the level-5 chapter (with a warning).
- Documents loose directly under the Manuscript folder go into a chapter named after it
  (Wordterm only allows scenes inside chapters).
- A document that has sub-documents: its text, then theirs, in one scene.
- Items with no title or a Scrivener default title ("Untitled Document" ...) are named
  `Scene1`, `Scene2` / `Chapter1`, ... like Wordterm's own defaults.
- Empty items are skipped unless they have a real title (an empty chapter named "Epilogue" is kept).
- Scene breaks such as `***` are ordinary text and come through unchanged.
- Paragraphs are separated by one blank line (`-compact`: a single newline). Names are made safe
  for Linux, Windows and macOS file systems; clashes get " 2", " 3", ...

Left out: formatting, notes, synopses, labels, status, keywords, research, trash, front matter, and
text that sits on a folder itself (you get a warning). It never overwrites an existing project folder.

## Build

```
./build.sh --native        # vet + test + build for this machine into dist/
./build.sh                 # all platforms
```

`internal/wtformat` is this tool's own copy of Wordterm's project format (versions 1 and 2), so it
does not depend on Wordterm's source. If Wordterm's format changes, update that package. Licensed
GPL-3.0 like Wordterm, from which that package derives.
