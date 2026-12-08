# galley: backlog

One item each, in no order. Done items move to the log at the end.

## Open

- **B-01 Math, M1:** a math font in the binary; the MathML elements `mtable`, `mtext`, `mspace`, `mstyle`, `menclose`, `mphantom` (see `galley-math.md`).
- **B-02 Math, M2:** TeX to MathML with treeblood, pinned to a commit, with a corpus of formulas.
- **B-03 Math, M3:** `stem` inline and block in the PDF renderer, equation numbers, the `Formula` tag, the diagnostic `pdf.math`.
- **B-04 Math, M4:** AsciiMath to MathML.
- **B-05 Math, M5:** macros, chemistry, `\eqref`.
- **B-06 HTML renderer.**
- **B-07 Man page renderer.**
- **B-08 Word (docx) renderer.**
- **B-09 OpenDocument (odt) renderer.**
- **B-10 Public API:** redesign of the inherited `pkg/typeset` packages for outside users (`galley-public-api.md`).
- **B-13 Block macros** that the PDF renderer does not know print their target in brackets and log `pdf.unsupported`; list which ones matter.
- **B-16 Narrow tables** sit at the left edge; add `align=center` and `float` for tables (images are done, see `galley-images.md`).
- **B-17 Overfull lines:** the line breaker accepts a line wider than the column when a word has no break point; report it and try harder (a higher tolerance, a last-resort break).
- **B-18 Boxes:** rounded corners, border width and colour, and the inset round-ended admonition bar, in slices R1 to R5 (`galley-boxes.md`, implemented).
- **B-20 Text alignment:** `base.align` in the theme accepts only `left` and `justify`; add `right` and `center` (Asciidoctor PDF's `text-align` takes all four). A block can choose its own with the roles `[.text-left]`, `[.text-right]`, `[.text-center]` and `[.text-justify]`, on a paragraph, a section or any block that holds text; the renderer ignores those roles today. The headings, captions and table cells have their own alignment in the theme.
- **B-21 Fonts by part and fonts from disk:** each part of the document may have its own font (admonitions in another font than the body, say). The theme declares fonts to load from disk (regular, bold, italic and bold italic files of a family, with a name), and refers to them by that name wherever it names a font: base, headings, code, admonitions, quotes, captions, head and foot, and so on. The three built-in families (serif, sans, mono) keep their names. A missing or unreadable file is an error of the theme check, and the PDF/A and PDF/UA outputs need the fonts embedded.

- **B-31 Move `testdata/fonts`:** the fixtures (43 references) belong beside their tests; waiting for the owner's decision.
- **B-23 Right-to-left documents:** Arabic and Persian packs ship with B-22, but setting a whole document right to left (paragraph direction, lists, tables, running heads) is not specified or done.
- **B-24 Block content in footnotes (a language extension):** AsciiDoc footnotes hold inline text only (Asciidoctor has no block footnotes), so a table, a list, a listing or a block image in a note cannot be written. Pictures, with or without a caption, work inline today (`image:a.png[title=Caption\]` inside `footnote:[...]`). A galley extension would need a syntax (an open block with a role such as `[footnote]`, or a `footnote:id[]` reference to a block defined elsewhere), a place in the AST (`Footnote.Blocks`), a layout (notes of several blocks that can split across pages), and a decision on how other processors read the same document. Not specified.

## Done

- 2026-12-08 B-32: the example theme is `testdata/example/theme/` with its own `images/logo.png`; the zip no longer holds the pictures of the document. Italian caution is `Cautela` (override in `pkg/locale/gen/overrides.yaml`).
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
