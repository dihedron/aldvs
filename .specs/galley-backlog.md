# galley: backlog

One item each, in no order. Done items move to the log at the end.

## Open

- **B-05 Math, M5 (rest):** macros through document attributes, `\eqref` as `<<id>>`.
- **B-06 HTML renderer.**
- **B-07 Man page renderer.**
- **B-08 Word (docx) renderer.**
- **B-09 OpenDocument (odt) renderer.**
- **B-10 Public API:** redesign of the inherited `pkg/typeset` packages for outside users (`galley-public-api.md`).
- **B-13 Block macros** that the PDF renderer does not know print their target in brackets and log `pdf.unsupported`; list which ones matter.
- **B-23 Right-to-left documents:** Arabic and Persian packs ship with B-22, but setting a whole document right to left (paragraph direction, lists, tables, running heads) is not specified or done.
- **B-24 Block content in footnotes (a language extension):** AsciiDoc footnotes hold inline text only (Asciidoctor has no block footnotes), so a table, a list, a listing or a block image in a note cannot be written. Pictures, with or without a caption, work inline today (`image:a.png[title=Caption\]` inside `footnote:[...]`). A galley extension would need a syntax (an open block with a role such as `[footnote]`, or a `footnote:id[]` reference to a block defined elsewhere), a place in the AST (`Footnote.Blocks`), a layout (notes of several blocks that can split across pages), and a decision on how other processors read the same document. Not specified.
- **B-35 Rename the product to aldvs** (decided 2026-12-08, after the printer's mark of Aldus Manutius, see `docs/common/artwork`). Reaches the module path (`github.com/dihedron/galley`), the repository, the program name, the docs, the theme and language file names, the diagnostics, `NOTICE.md` and the logo. Needs a plan first: what changes, in what order, what the old name keeps working as. Not specified.
- **B-36 Revise the command line:** every command, subcommand and option, for one consistent scheme, for example `-b pdf` becomes `-f` or `--format pdf`, with `-i` or `--input` and `-o` or `--output` (the owner wrote `-Oo`; to be confirmed). The scheme has to be drafted and agreed before any code changes: a spec of the commands, short and long names, defaults, and what happens to the old names (kept, deprecated, removed). Not specified.
- **B-38 Send the treeblood fixes upstream:** `go.mod` points `github.com/wyatt915/treeblood` at the fork `github.com/dihedron/treeblood` (branch `audit-fixes`, commit `b65f8cc`: parser hang, invalid XML, nesting and macro limits, `go 1.24`). Open pull requests to Wyatt915/treeblood, one per fix, then drop the `replace` when a release has them. Needs the owner's say before anything is posted upstream.

## Done

- 2026-12-08 B-03 (rest): display formulas are numbered, `(1)` at the right margin, when the document sets `:eqnums:` (not `none`) or the block has an id; an inline formula breaks across lines after a relation (penalty 500) or a binary operator (700) of its top level; the veraPDF test now holds inline, display, AsciiMath and chemistry formulas and a numbered one (checked by CI; veraPDF is not installed on the dev machine). Found on the way and fixed: `\frac12` and `\boxed` in the treeblood fork, `merror` is now an error (the formula is shown as written), a leading blank of `\text{ and}` is kept. Not done: a cross-reference to a numbered equation (`\eqref`, B-05).
- 2026-12-08 B-05 (chemistry): `\ce{...}` works through treeblood's mhchem: reactions, equilibria, ions, hydrates, isotopes. Found on the way: the fork dropped the number after `*` or `.` (`CuSO4*5H2O`), fixed there (a172cd0); `<mmultiscripts>` with `<mprescripts/>` is read, and the prescripts are set left aligned over each other. Not checked: `\ce` in AsciiMath, the arrows with long labels, `\bond`.
- 2026-12-08 B-04 (math M4): `pkg/render/pdf/asciimath` converts AsciiMath, the default notation of `stem`, to MathML (symbol table, `/` fractions, scripts, big operators with limits in display, `sqrt`/`root`/`frac`, accents, `text`, matrices `[[a,b],[c,d]]`, stretchy brackets); depth and size limits. `bb`, `bbb`, `cc`, `fr`, `sf`, `tt` set the Unicode alphabets (ASCII letters and digits only); `cancel` draws a diagonal strike (`menclose` reads the diagonal strikes too).
- 2026-12-08 B-03 (first part): `stem:[...]` and `[stem]` blocks in LaTeX are set in Latin Modern Math (`pkg/render/pdf/math.go`); display formulas are centred and tagged `Formula` with the TeX as alternative text; a formula that cannot be read, is shown as written with a `pdf.math` warning. Math is set at the size of the text, also inside a heading or a box with another size.
- 2026-12-08 B-37: `logo-dark.svg` and `.png` (white on black); `README.md` opens with the logo, black on white or white on black by the reader's colour scheme.
- 2026-12-08 B-02 (math M2): `pkg/render/pdf/mathtex` converts TeX to MathML with treeblood v0.1.16 (pinned by version; it has tags now) and cuts its annotation out, which is not well-formed for matrices; the MathML reader accepts HTML entities. A corpus of 16 formulas (quadratic formula, integral, sums and products with limits, matrices, cases, aligned, accents, Greek, `\text`, limits, binomial, fences, `\boxed`) lays out with no error, inline and display. Not done: the visual check against a TeX rendering, which needs the renderer (B-03).
- 2026-12-08 B-01 (math M1): Latin Modern Math is embedded (`mathfont`); the MathML reader and the engine take `mtable` (with `mtr`, `mtd`, `mlabeledtr` labels dropped), `mtext`, `mphantom` and `menclose` (box, top, bottom, left, right, horizontalstrike; the diagonal strikes, `longdiv` and the other notations draw nothing). `mtext` is set in the math font, not the text font; `mtd` spans and `rowalign` are not read.
- 2026-12-08 B-16, B-17, B-18, B-20, B-21: tables take `align` and `float` (and `pdf.block.table.align`); a word wider than the line is broken as a last resort and reported (`pdf.overfull`); boxes were done (R1 to R4, the spec says so now); `pdf.text.align` takes right and center, and the roles `text-left`, `text-right`, `text-center` and `text-justify` work; admonition, example, sidebar, quote, table and caption have a `font` key. Left: code blocks and table cells are not set again for overfull words; a floated table cannot break across pages; no `font` for lists.
- 2026-12-08 B-31: `testdata/fonts` stays at the root: twelve fonts shared by about thirty packages; copies would only duplicate them.
- 2026-12-08 B-32: the example theme is `testdata/example/theme/` with its own `images/logo.png`; the zip no longer holds the pictures of the document.
- 2026-12-08 B-15, B-30, B-33, B-34: `image:cover.jpg[fit=cover]` fills a cover page and crops (bitmaps; a drawing keeps fit); capitals follow the language of the labels (Turkish and Azeri `i` is `İ`); roles on `^sup^` and `~sub~`; `border-style` (`solid`, `dashed`, `dotted`, `dash-dot`, `dash-dot-dot`, `double`) in the theme and on a block, for boxes, tables and image frames. Left: a theme key for the cover fit, the style of the side rules of a quote, a style on the admonition bar.
- 2026-12-08 B-25 to B-29: `role`, `color`, `background` and `font` in the attribute list of a link, a reference or an icon; roles on `*bold*`, `_italic_` and `` `mono` ``; bold, italic and lines from the roles of a block; `[colour=…]` and roles on a section colour its title only; `:figure-caption!:` and its kin drop the label and the number. Left: roles on `^sup^` and `~sub~` (B-33).
- 2026-12-08 B-19 Inline icons: `icon:name[]` with Font Awesome 6 Free (Solid, Regular, Brands) in the binary; size, role and set; unknown names warn `pdf.icon`.
- 2026-12-08 B-22 Locales: 29 embedded packs, `--lang`, `--lang-dir`, `lang list|dump|check`; tests with Chinese, Arabic and bidi. The unset caption is B-29.
- 2026-12-08 B-14 Nesting of inline marks: `_*text*_` and `_#text#_` nest as in Asciidoctor; the spec I-1a records that galley is more lenient than the draft.
- 2026-12-08 B-12 Windows: the PDFs are the same as on Linux; the Windows runner's pdftotext is Xpdf 4.06, which drops page numbers from the contents lines with `-layout`. CI installs Poppler there, and the two contents tests skip only when pdftotext is Xpdf's.
- 2026-12-08 B-11 Release: key made and published (BBAC4AC5…), v0.1.0 published by CI.
- 2026-12-08 Release v0.1.0 published by CI with signed checksums, SBOMs, packages, man page, manual and completions.
- 2026-12-08 Callouts are numbered discs in the code and in the callout list, and the comment mark before one is dropped (PN-5).
- 2026-12-08 Conditionals and includes: `ifdef`, `ifndef`, `ifeval`, one-line forms, nesting, `include::` with `tag`, `lines` and `leveloffset` work in the PDF; the sample shows them.
- 2026-12-08 Numbered lists: arabic, lower and upper alpha, lower and upper roman, lower Greek, `start`, `reversed`, by depth; bullets by depth and style (PN-1).
- 2026-12-08 Nested ordered list numbering (PN-1).
- 2026-12-08 Folio after covers and the title page (PN-2).
- 2026-12-08 Hyphenation language per block (PN-3).
- 2026-12-08 `:toc: left` and `right` read as `auto` (PN-4).
