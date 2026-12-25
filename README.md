<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/common/artwork/logo-dark.svg">
    <img alt="aldvs: the dolphin and anchor of Aldus Manutius" src="docs/common/artwork/logo.svg" width="220">
  </picture>
</p>

# aldvs

`aldvs` turns [AsciiDoc](https://asciidoc.org) into PDF, and into Word (`.docx`) for a document that is edited afterwards, into HTML5 with the markup of Asciidoctor, and into EPUB 3 books. It is a command and a Go library: the command reads a document and writes a book, a report or an article; the library is the typesetting engine under it, which you can also use on its own. It has no C dependencies and no plugins: one static program.

**See what it sets:** three example documents of the repository are set by every release: [a book](https://github.com/dihedron/aldvs/releases/latest/download/aldvs-showcase-book.pdf) ([testdata/example/book.adoc](testdata/example/book.adoc)), [an article](https://github.com/dihedron/aldvs/releases/latest/download/aldvs-showcase-article.pdf) ([testdata/example/article.adoc](testdata/example/article.adoc)) and [an article in Arabic, set right to left](https://github.com/dihedron/aldvs/releases/latest/download/aldvs-showcase-article-rtl.pdf) ([testdata/example/article-rtl.adoc](testdata/example/article-rtl.adoc)), each with a tagged PDF/UA version (`-ua` before `.pdf`). The article is also set [with an outlined DRAFT behind every page](https://github.com/dihedron/aldvs/releases/latest/download/aldvs-showcase-article-draft.pdf), by a theme that extends the example one with a watermark ([testdata/example/theme-draft](testdata/example/theme-draft)). The book is also set [as a trade book](https://github.com/dihedron/aldvs/releases/latest/download/aldvs-showcase-book-oreilly.pdf) with the `oreilly` theme of [aldvs-themes](https://github.com/dihedron/aldvs-themes). The [manual](https://github.com/dihedron/aldvs/releases/latest/download/aldvs-manual.pdf) is an AsciiDoc file set by `aldvs` too. All are uploaded with each release; build them yourself with `make showcase`.

> **Early release.** Until 1.0.0 there is no compatibility promise: the library API is being redesigned ([.specs/aldvs-public-api.md](.specs/aldvs-public-api.md)) and may change between releases.

## The name

Aldus Manutius (c. 1450 to 1515) was a scholar who became a printer. He moved to Venice around 1490 and set up the Aldine Press there, where he printed his first dated book in 1495. Three things he did are the reason this project carries his name.

- **He made books small enough to carry.** From 1501 he published the classics (Virgil first, then Horace, Ovid, Dante, Petrarch) in octavo, a sheet folded three times: pages of about 15 by 10 cm, cheap, and made for the hand rather than the lectern. A reader could own a library and take it along.
- **He had the type made for it.** The first italic was cut for him by the punchcutter Francesco Griffo, after the handwriting of humanist scribes. It was narrow and set more text on a small page; in the first octavos it was the face of the whole book, not a mark of emphasis. His roman, also cut by Griffo, is the ancestor of the Bembo type still in use.
- **He took trouble over the text.** The Aldine Press printed many Greek classics for the first time, among them Aristotle in five folio volumes. He founded an academy of Greek scholars to promote them, and his books are as much a work of scholarship as of printing.

His mark, an anchor with a dolphin, first appeared in 1499 and became the press's trademark in 1501. It comes with the motto *festina lente*, make haste slowly: the care that good books need. It is the mark in the logo above, and the inscription on it, AL DVS, is why the name is written with a V. `aldvs` aims at the same things: the page set with care, in a form that anyone can carry and read.

Sources: [Aldus Manutius](https://www.encyclopedia.com/people/literature-and-arts/libraries-books-and-printing-biographies/aldus-manutius) (Encyclopedia.com, for the press, the Greek editions, the academy and the mark), [The Aldine octavo](https://www.lirecreer.org/entries/the-aldine-octavo/) (Lire & Récréer), [Hypnerotomachia Poliphili](https://en.wikipedia.org/wiki/Hypnerotomachia_Poliphili) (the roman type of 1499 that became Bembo).

## What it does

- **Text that is set like TeX sets it**: Knuth-Plass line breaking, hyphenation from pattern files (45 languages), OpenType shaping (a Go port of HarfBuzz), bidirectional text, Arabic, Hebrew, Indic and Thai scripts.
- **A document, not just a paragraph**: headings, lists, tables with spans, admonitions, quotes, listings with highlighting, footnotes, a table of contents, an index, a glossary, a bibliography, images, Mermaid diagrams, covers, landscape sections, and the `book` doctype with chapters and a title page.
- **Mathematics and chemistry** in `stem`: LaTeX, AsciiMath and `\ce{...}` (mhchem), set with an OpenType math font (Latin Modern Math is built in).
- **Accessible, archival PDF**: tagged PDF/UA-1 and PDF/A-3b, checked with veraPDF in CI.
- **Themes**: the look of the PDF (page, fonts, colours, headings, boxes, running heads and feet) is a theme file; you can extend the default one. Theme packs can also come from an HTTPS repository (`--theme-dir https://...`), checked by SHA-256 and cached.
- **Safe by default** on input you do not trust: files are read only below the document's directory, and every parser has limits on depth and size and is fuzzed.
- **AsciiDoc as the specification says**: it follows the AsciiDoc Language ASG and TCK; the [conformance register](docs/conformance.md) lists where it differs from Asciidoctor, and why.

## Install

Each [release](https://github.com/dihedron/aldvs/releases) has archives for Linux, macOS and Windows (amd64 and arm64), `.deb`, `.rpm` and `.apk` packages, and an `.msi` installer for Windows (it puts `aldvs` on the PATH; it is not covered by the signed checksums), with the man page and completion scripts for bash, zsh, fish and PowerShell. The checksums are signed; the manual shows how to check them.

From source, with Go 1.27 or later:

```bash
go install github.com/dihedron/aldvs/cmd/aldvs@latest
```

## Use

```bash
aldvs document compile -f pdf -o book.pdf book.adoc           # AsciiDoc to PDF
aldvs document compile -f pdf -O pdfua=1 -o book.pdf book.adoc # tagged PDF/UA-1
aldvs document compile -f pdf -O pdfa=3b -o book.pdf book.adoc # PDF/A-3b
aldvs document compile -f docx -o book.docx book.adoc         # AsciiDoc to Word
aldvs document compile -f html5 -o book.html book.adoc        # AsciiDoc to HTML
aldvs document compile -f pdf -a stem=latexmath doc.adoc      # a document attribute
aldvs document compile -f pdf --strict doc.adoc                # refuse the extensions of aldvs to AsciiDoc
aldvs document parse doc.adoc                                 # the syntax tree as JSON
aldvs renderer list                                           # the output formats
aldvs theme init mytheme                                      # a theme to start from
aldvs version -v                                              # about this build
```

A formula is `stem:[sqrt(x^2+y^2)]` inline, or a `[stem]` block; `:stem: latexmath` makes LaTeX the default notation, and `latexmath:[\ce{2H2 + O2 -> 2H2O}]` sets chemistry. [docs/manual/aldvs.adoc](docs/manual/aldvs.adoc) is the manual.

### In a GitHub Actions workflow

The repository is also an action: it installs a release of `aldvs` (its signed checksums and the archive's checksum are verified first) and compiles your documents, on Linux, macOS and Windows runners. It is listed on the GitHub Marketplace as [aldvs compile documents](https://github.com/marketplace/actions/aldvs-compile-documents).

```yaml
steps:
  - uses: actions/checkout@v7
  - uses: dihedron/aldvs@v0.21.1
    with:
      files: docs/**/*.adoc          # paths or globs, one per line (** not on macOS)
      format: pdf                    # aldvs renderer list
      output-dir: docs-out
      artifact-name: documentation   # optional: upload the output
```

Other inputs: `version` (default `latest`), `options` (renderer options, one `name=value` per line, as `-O`), `attributes` (`-a`), `theme`, `theme-dir`, `strict`. Outputs: `output-dir` and `version`. The design and its threat model are in [.specs/aldvs-github-action.md](.specs/aldvs-github-action.md).

## The library

The typesetting engine is a library. You give it boxes of text, images and tables, it breaks them into lines and pages and writes the PDF.

| Package | |
| :-- | :-- |
| `pkg/asciidoc` | The AsciiDoc syntax tree, the parser and the resolver. |
| `pkg/render` | The renderer interface and registry; `pdf`, `docx`, `html5`, `epub` and `text` are built in. |
| `pkg/typeset` | The box-and-glue engine: `frontend` (paragraphs, tables, fonts, languages, math), `flow` (the page builder), `document`, `node`, `font`, `bag`, `color`. |
| `pkg/text` | Text processing: `textshape` (shaping, font tables, subsetting), `bidi`, `hyphenation`, `lang`, `linebreak` (line, grapheme and word breaks, UAX #14 and #29). |
| `pkg/pdf`, `pkg/svgreader` | The PDF writer and the SVG reader; each usable on its own. |
| `pkg/theme`, `pkg/locale`, `pkg/metadata` | Themes, the labels of the languages, and the build metadata. |

The [Go reference](https://pkg.go.dev/github.com/dihedron/aldvs) lists every type and function.

### A first program

A `main.go` that sets one paragraph. The result is

<img src="readme-sample.png" alt="typeset text from the frog king" width="200"/>



```go
package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
)

var (
	str = `In olden times when wishing still helped one, there lived a king whose daughters
	were all beautiful; and the youngest was so beautiful that the sun itself, which
	has seen so much, was astonished whenever it shone in her face.
	Close by the king's castle lay a great dark forest, and under an old lime-tree in the forest
	was a well, and when the day was very warm, the king's child went out into the
	forest and sat down by the side of the cool fountain; and when she was bored she
	took a golden ball, and threw it up on high and caught it; and this ball was her
	favorite plaything.`
)

func typesetSample() error {
	f, err := frontend.New("sample.pdf")
	if err != nil {
		return err
	}

	f.Doc.Title = "The frog king"

	if f.Doc.DefaultLanguage, err = frontend.GetLanguage("en"); err != nil {
		return err
	}

	// Load a font, define a font family, and add this font to the family.
	ff := f.NewFontFamily("text")
	ff.AddMember(
		&frontend.FontSource{Location: "testdata/fonts/CrimsonPro-Regular.ttf"},
		frontend.FontWeight400,
		frontend.FontStyleNormal,
	)

	// Create a recursive data structure for typesetting initialized with the
	// text from the top (but with space normalized).
	para := frontend.NewText()
	para.Items = []any{strings.Join(strings.Fields(str), " ")}

	// Format the text into a paragraph. Some of these settings (font family and
	// font size) can be part of the typesetting element.
	vlist, _, err := f.FormatParagraph(para, bag.MustSP("150pt"),
		frontend.Leading(bag.MustSP("14pt")),
		frontend.FontSize(bag.MustSP("12pt")),
		frontend.Family(ff),
	)
	if err != nil {
		return err
	}

	// Output the text and finish the page and the PDF file.
	p := f.Doc.NewPage()
	p.OutputAt(bag.MustSP("1cm"), bag.MustSP("26cm"), vlist)
	p.Shipout()
	if err = f.Doc.Finish(); err != nil {
		return err
	}
	return nil
}

func main() {
	starttime := time.Now()
	err := typesetSample()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("finished in ", time.Now().Sub(starttime))
}
```


To get a PDF/UA (universal accessibility) document, insert the following lines before `.OutputAt...` and add `"github.com/dihedron/aldvs/pkg/typeset/document"` to the import section.

```go
	f.Doc.RootStructureElement = &document.StructureElement{
		Role: "Document",
	}

	para := &document.StructureElement{
		Role:       "P",
		ActualText: str,
	}
	f.Doc.RootStructureElement.AddChild(para)

	vlist.Attributes = node.H{
		"tag": para,
	}
```

## Build

```bash
make          # lint, then build
make test     # tests with the race detector
make check    # lint and test: run before every commit
make sample   # testdata/example/book.adoc to testdata/example/book.pdf
make showcase # the PDFs that a release uploads, in build/pdf
make cover    # coverage.txt
make fuzz     # every fuzz target
make help     # list the targets
```

## More

- [docs/manual/aldvs.adoc](docs/manual/aldvs.adoc): the manual; [docs/man/aldvs.1](docs/man/aldvs.1): the man page.
- [docs/conformance.md](docs/conformance.md): where aldvs follows the specification, Asciidoctor, or neither.
- [.specs/](.specs): the specifications and the backlog; [AGENTS.md](AGENTS.md): how the project is run.

## License

`aldvs`'s own work is under the [BSD 3-Clause License](LICENSE). It began from, and still contains, the work of others; their licences are reproduced in [licenses/](licenses), one file per contribution, and apply wherever they are applicable. [NOTICE.md](NOTICE.md) says where each part comes from.

The hyphenation patterns are not part of the library: they are files in [patterns/](patterns), each language with its own `LICENSE-<tag>.md`, and a program names the directory. Some sets are GPL, LGPL or MPL. Romanian is not shipped: its patterns state no licence.
