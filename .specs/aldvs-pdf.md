# aldvs: the PDF renderer

- **Document version:** `0.1.0`
- **Status:** Approved by the owner on 2026-12-07. Nothing here is built. It refines `aldvs_specification.md` §6.3 (FR-19 to FR-21) and §6.5 (themes) and uses the page builder of `aldvs-page-builder.md`.
- **Package:** `pkg/render/pdf`, registered as `pdf`. It implements `render.Renderer` and `render.Themer`.

## 1. Purpose and scope

The renderer turns a parsed and resolved document (`pkg/asciidoc/ast`, after `resolve.Document`) into a PDF file with no program outside the binary (FR-19). It is written in slices; this specification says what the whole renderer does and which slice delivers what (section 8). Right-to-left and complex scripts, math, diagram generation and PDF/X are out of scope (`aldvs_specification.md` §3).

## 2. Pipeline

1. **Read the theme** (section 5) and the options (section 6); refuse a theme that does not compile.
2. **Collect assets** through `Host.Asset` only: fonts named by the theme, images named by the document. Check sizes before decoding (T-04).
3. **Build blocks.** Walk the tree and turn each block into one or more `flow.Block` values: a paragraph through `frontend.FormatParagraph` (fonts, hyphenation, Knuth-Plass line breaking), a table into rows with a repeated header, an image into an unsplittable block. Inline formatting becomes font, colour and decoration changes inside the paragraph.
4. **Lay out** with `flow.Layout` into pages. The table of contents needs the page numbers of what follows it: the renderer lays out twice (the first pass finds the pages of the headings, the second writes the contents with them) and stops after the second pass; a change of the number of pages of the contents is repeated at most three times, then reported.
5. **Ship** the placements with `flow.Ship`: running head and foot per page, destinations for anchors, links, outline entries.
6. **Write** the file through `Host.Create`. Nothing is visible until the conversion succeeds (INV-7).

## 3. What the document becomes

| Source | PDF |
| :--- | :--- |
| Document title, author, revision | Title page when the theme asks for one (`title-page`), else a title above the first block; document information dictionary and XMP |
| Sections | Headings at the theme's size for their level; destinations; outline (bookmarks) entries nested by level; section numbers when `sectnums` is set |
| Paragraphs | Justified or ragged text per the theme; hyphenation by the language of the document (`lang`); orphans and widows 2 and 2 |
| Strong, emphasis, monospace, mark, super and subscript | Font variant, colour, background, raised or lowered text |
| Links, xrefs | Link annotations; an xref to the document is an internal destination, a URL is an external link; the xref text is as the resolver set it |
| Footnotes | Numbered notes at the foot of the page that holds the reference (slice P4) |
| Lists | Bullets, numbers and description terms with hanging indents; nesting indented; checklists with box glyphs |
| Listing, literal, pass and stem | Monospace blocks on a background with an optional border; long lines wrap at the area edge (never clipped); source highlighting with chroma where a language is given |
| Admonitions | A labelled block with a rule or a coloured side bar |
| Sidebar, example, quote, verse, open | Blocks with the theme's border, background and indent; attribution for quotes |
| Tables | Column widths from `cols`, alignment, spans, header and footer rows, repeated header across pages, borders and zebra stripes per the theme; `a` cells hold blocks |
| Images | PNG, JPEG, SVG at the width given or the page's; centred; a caption from the title; an image that does not fit is scaled down, never cut |
| Page break, thematic break | A new page; a rule |
| Table of contents | When `toc` is set: titles, dot leaders, page numbers, links; depth from `toclevels` |
| Index terms | An index at the end when `indexterm` entries exist and the theme asks for it (slice P5) |
| Anything not listed | A diagnostic (`pdf.unsupported`) and the node's text (FR-15) |

## 4. Fonts, text and language

- **P-1** Fonts are embedded as subsets with a `ToUnicode` map, so that the text can be extracted and searched. A font that lacks a glyph is reported once per font (`pdf.glyph`) and the text falls back to the next font of the theme's fallback list, then to the replacement glyph.
- **P-2** The renderer carries a default family set (a serif, a sans-serif and a monospace, with bold and italic) under a licence that allows redistribution; the theme may name other font files, read through `Host.Asset`. The set is chosen in open issue OI-2.
- **P-3** The document language (`lang`, default `en`) selects the hyphenation patterns and the quote characters. An unknown language is reported (`pdf.lang`) and hyphenation is off.
- **P-4** Left-to-right text only in this specification; text in a right-to-left script is laid out in logical order and reported once (`pdf.bidi`).

## 5. Theme

- **P-5** The theme is a YAML file (FR-21). `DefaultTheme` returns a complete, commented file; rendering with no theme equals rendering with it (FR-34). `CheckTheme` validates the keys, the types, the units and the references to fonts and images, and returns problems with line and column (FR-35).
- **P-6** Groups: `page` (size, margins, columns later), `fonts` (families, fallbacks), `base` (size, line height, colour, alignment), `heading` (per level: font, size, colour, spacing, numbering), `link`, `code` (font, size, background, border, padding), `block` (indent, spacing, border, background), `admonition` (label, icon glyph, colours), `table` (borders, stripes, header font, cell padding), `list` (indent, marker), `header` and `footer` (content with `{page-number}`, `{page-count}`, `{doctitle}`, `{section-title}`; recto and verso), `title-page`, `toc`, `caption`.
- **P-7** Units are `pt`, `mm`, `cm`, `in` and `em`; colours are `#rrggbb`. A value of the wrong type or unit is a theme error, never a silent default. Unknown keys are reported as warnings.
- **P-8** A theme cannot widen the safe mode: it names files only through `Host.Asset` (FR-36).

## 6. Options

`page-size` (`A4`, `Letter`, or `WxH` in mm), `compress` (default on), `pdf-version`, `pdfa` (`off`, `3b`), `pdfua` (`off`, `1`), both set from the command line with `-O name=value`, `creation-date` (RFC 3339; fixes the date so that the output is deterministic), `producer`. Document attributes that matter: `doctitle`, `author`, `lang`, `toc`, `toclevels`, `sectnums` (or `numbered`), `sectnumlevels`, `imagesdir`, `source-highlighter`, `pdf-theme` (a theme file name, read through the host).

## 7. Rules for every slice

- **P-9 Deterministic.** The same document, theme and options give the same bytes, with `creation-date` fixed (rule 4 of `aldvs-public-api.md`; the specification has no invariant for it yet). No map-order, time or random value reaches the output.
- **P-10 Limits.** Image pixels, SVG depth and element counts, font files per document, pages (default 20,000), and the total of the input bytes are bounded; the defaults are in the options and every breach is a diagnostic or a clean error, never an out-of-memory failure (T-04). A cancelled context stops the work between blocks.
- **P-11 No panics.** The renderer recovers at its boundary and returns an error; a failed conversion leaves no partial output (FR-23).
- **P-12 Diagnostics** carry the source span of the node where it is known: `pdf.unsupported`, `pdf.glyph`, `pdf.lang`, `pdf.image` (missing or unreadable), `pdf.overflow` (a block taller than a page), `pdf.toc` (the contents did not settle), `pdf.limit`.
- **P-13 Performance.** A 10,000-line document converts in under 3 s on a 4-core machine (NFR-1).
- **P-14 Two-pass stability.** The table of contents loop ends: after the third pass the last result is kept and `pdf.toc` is reported.

## 8. Slices

| Slice | Delivers | Needs |
| :--- | :--- | :--- |
| **P1** | The renderer skeleton and the theme: registration, `Themer`, default theme, page, fonts, base text; headings, paragraphs, inline formatting, page numbers in the foot; lists (the marker is part of the first line: a hanging indent comes with P2); listing and literal blocks; page and thematic breaks; document information; the creation date is fixed by the option `creation-date` or by `SOURCE_DATE_EPOCH`, and then the document IDs are fixed too (output is reproducible); tables, footnotes and admonitions are set in a plain form with an `info` diagnostic (`pdf.unsupported`) until their slice; the outline and links come in P2 (they need named destinations) and hyphenation in P5 (it needs the pattern files); the conformance suite for renderers | `flow` as it is; default fonts (OI-2) |
| **P2** | Delivered in four parts: (a) hanging list indent, anchors, links and xrefs to anchors, the outline; (b) images (PNG, JPEG); (c) tables (spans, header, repeated header, borders); (d) the table of contents (up to three layouts until the page numbers settle, `pdf.toc` if they do not; `toc`, `toclevels`, `toc-title`, `toc-placement=macro` with the `toc::[]` macro) | table builder of `frontend`; image import of `pkg/pdf` |
| **P3** | Admonitions, sidebar, example, quote and verse (each a one-cell box that may break across pages), block titles, captions; title page (`title-page`); running head and foot in three zones with recto and verso and the placeholders `{page-number}`, `{page-count}`, `{doctitle}`, `{author}` and `{section-title}` (the top-level section the page is in) | none |
| **P4** | Footnotes at the foot of the page where the reference is (the page builder reserves room, FR-12); SVG images, drawn as vectors with the document's fonts for their text | page builder, `pkg/svgreader` |
| **P5** | Source highlighting (chroma); index (the terms of the document, set in the section with the style `index`, with the pages where each begins and the layout loop of the contents);  hyphenation per language (ten embedded pattern sets, `lang`, theme `base.hyphenate`); checklists | chroma |
| **P6** | PDF/A-3b and PDF/UA-1 output with a tagged structure tree, validated with veraPDF in CI | tagged content in the builder |

## 9. Acceptance

- **PA-1** The renderer passes the renderer conformance suite (FR-24) with the same results as `text`.
- **PA-2** A sample book converts to a PDF that has every feature of FR-20 that its slice delivers, checked by text extraction (page by page) and by reading the outline, links and page count back from the file (AC-04).
- **PA-3** Output with a fixed `creation-date` is identical across runs and across `GOOS` and `GOARCH` of the CI matrix.
- **PA-4** `go test -race` passes; fuzz targets run the block builder on arbitrary trees; coverage 80% or more on new code.
- **PA-5** The Asciidoctor documentation sources and `data/reference/syntax.adoc` convert with no panic and no unexplained diagnostic (AC-03).
- **PA-6** `pdfcpu validate` accepts every file the tests write; from slice P6, veraPDF accepts the PDF/A-3b and PDF/UA-1 files (the CI job `veraPDF`; the test runs where `VERAPDF` names the program).
- **PA-7** A PDF/UA file has a structure tree: Document, H1-H6, P, Figure with alt text, L/LI/Lbl/LBody for lists, Table/TR/TH/TD for tables. The repeated header of a table, the running head and foot and the page decoration are artifacts.
- **PA-7** The default theme and the default fonts are covered by the licence notices in `NOTICE.md`.

## 10. Open issues

| ID | Question | Proposal |
| :--- | :--- | :--- |
| OI-1 | Where do the first blocks of the builder get their fonts in tests, with no network? | Bundle the default fonts with `go:embed` |
| OI-2 | Which default fonts? | (closed, owner 2026-12-07) Noto Serif, Noto Sans and Noto Sans Mono, SIL OFL 1.1, unmodified files, licence text in `NOTICE.md`; Latin, Greek and Cyrillic builds first; Noto Sans Mono has no italic: a diagnostic, no synthetic slant; subsets only in the output |
| OI-3 | Compatibility with `asciidoctor-pdf` themes | None (FR-21); a conversion tool may come later |
| OI-4 | Two columns, floats and side notes | After P6; they are builder slices first |
| OI-5 | PDF/A-2b and PDF/A-4 | After v0.1 (`aldvs-public-api.md` OI-5) |
| OI-6 | Is a title page the default for `doctype=book`? | Yes: the theme's `title-page` is on for books and off for articles |

## Book, audio and video

- **PB-1** `doctype: book` gives the document a title page (as `title-page` does), puts the table of contents on a page of its own, and starts each part (level 0) and chapter (level 1) on a new page. `toc` takes any value: `left` and `right` are for HTML and mean the same as `toc` here.
- **PB-2** An `audio` or `video` block macro is a line "Audio: name" or "Video: address". When the target is an address, or a `youtube` or `vimeo` video, the text is a link; a PDF page cannot play media.

## Mermaid and covers

- **PM-1** A listing with the style `mermaid` (`[mermaid]`) or the language `mermaid` (`[source,mermaid]`) is a diagram, drawn as vectors in the text width, centred, with the title of the block as the caption of a figure. The drawing is made by `internal/mermaid`, our maintained copy of `github.com/f1sherb0y/mermaid-go` (MIT, `.specs/aldvs-mermaid.md`; the ELK layout it needs is EPL-2.0, see `NOTICE.md`), with the embedded Noto Sans for the measuring. A diagram that cannot be drawn is reported (`pdf.mermaid`) and its source is shown; a source over 256 KiB is left out.
- **PM-2** `front-cover-image` and `back-cover-image` name an image (a path, or `image:path[]`, under `imagesdir`). Each is on a page of its own, as large as the text area allows and centred, with no running head or foot, before the title page and after the last page. A missing image is reported (`pdf.image`) and left out. The title page has no head or foot either.
- **PL-1** A section with the attribute `page-layout=landscape` begins on a new page that is wide and short (width and height swapped); the next section returns to portrait. Footnotes, the running head and foot follow the page's own width. Flow: a block may carry its own `Area`; `Ship` sizes each page to its area plus the margins.
- **PL-2** A zone of the running head or foot (theme `header` and `footer`, `left`, `center`, `right`) may hold `image:file[height=…,width=…]`, found under `imagesdir`. The picture is embedded once however many pages show it. A missing picture is reported once (`pdf.image`) and left out.
- **PC-1** A front or back cover image fills the whole page, to its edges, with no running head or foot; a picture taller than the page is fitted to the height.
- **PF-1** A character the family of a paragraph lacks, such as an arrow, is taken from the mono face, glyph by glyph.
- **PN-1** An ordered list is numbered by its depth: arabic, then lower alpha, lower roman, upper alpha and upper roman; the style of the block (`[arabic]`, `[decimal]`, `[loweralpha]`, `[upperalpha]`, `[lowerroman]`, `[upperroman]`, `[lowergreek]`) overrides it, `start=N` begins at N and the option `reversed` counts down. An unordered list has a disc, a circle, then a square by depth; the style `disc`, `circle`, `square` or `no-bullet` overrides it. A number past the range of its style (a roman number over 3999) is written in arabic.
- **PN-2** The page number of a head or foot (`{page-number}`, `{page-count}`), of the table of contents and of the index is the folio: pages with no head or foot (covers, title page) are not counted, so the first page of the text is page 1. Recto and verso follow the folio.
- **PN-3** The attribute `lang` on a block (`[lang=de]`) sets the hyphenation language of that block and what is in it; a language with no patterns leaves the document language.
- **PN-5** A callout, `<1>` at the end of a line of code (after an optional comment mark `#`, `//`, `--` or `;;`) and `<1>` at the start of an item of a callout list, is drawn as a dark disc with the number in white, as tall as the text. A mark in the middle of a line is code.
- **PF-2** The theme value `footnote.indent` is the distance from the left edge of the second and later lines of a footnote and of the text after its number; `0`, the default, sets the later lines flush with the number. It is not negative.
- **PF-3** The theme values `footnote.block-indent` (the room of the number of a footnote of blocks, `[footnote#id]`, and the distance of its blocks from the left edge; `0` is one and a half times the text size) and `footnote.block-gap` (the space between the blocks of such a note and after it) are not negative.
- **PN-4** The values of `toc` (`auto`, `left`, `right`, `preamble`, `macro`) place the table of contents before the text; `macro` places it at the `toc::[]` macro. `left` and `right` have no meaning on paper and are read as `auto`.
- **PM-3** The role `highlight` on a span in `#...#` adds the highlight to the lines the roles `underline`, `overline` and `line-through` draw.
