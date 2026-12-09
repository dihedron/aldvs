# aldvs: the Word renderer (`docx`)

- **Document version:** `0.1.0`
- **Status:** Approved with the recommendations of section 9; built, with the `docx:` theme section (section 5), floating pictures and tables, and running heads with zones; syntax colours (Chroma, as the PDF) and embedded fonts (`font.embed`, obfuscated `.odttf`) built; SVG pictures built too (`svgreader.Rasterize`, a bitmap beside the drawing). Not opened in Word or LibreOffice: checked for structure only.
- **Module:** `github.com/dihedron/aldvs`

## 1. What it is

A renderer, `-b docx`, in `pkg/render/docx`, behind the same `Renderer` interface as `pdf` and `text`. It writes an Office Open XML package (`.docx`: a zip of XML parts) from a parsed and resolved document. It has no program outside the binary: the container is `archive/zip` and the parts are written by hand with `encoding/xml`, so that no dependency is added (the licence rule of the project, `aldvs_specification.md` OI-9).

The point of the format is that the output is **edited afterwards**: so the document uses Word's own structures (styles, lists, fields, footnotes, captions), not a picture of a page. Where PDF fixes the look, docx sets the meaning and leaves the look to the styles.

## 2. Goals and non-goals

Goals: a document that opens in Word, LibreOffice and Pages without a repair prompt; headings, paragraphs, lists, tables, images, footnotes, cross-references, a table of contents, an index, captions, headers and footers, formulas, right-to-left text; styles that a person can change and that the theme sets.

Non-goals for the first version: the page layout of the PDF (no pagination, no keep-together decisions, no hyphenation patterns: Word does them); syntax highlighting; Mermaid and other generated drawings beyond what the PDF renderer already turns into a picture; macros, content controls, comments and tracked changes; the `.doc` binary format; the Word 2007 compatibility mode.

## 3. The package

A docx is a zip with these parts, all written from one pass over the document:

| Part | Holds |
| :--- | :--- |
| `[Content_Types].xml`, `_rels/.rels` | the container |
| `word/document.xml` | the body |
| `word/styles.xml` | the styles, from the theme (section 5) |
| `word/numbering.xml` | the list definitions |
| `word/footnotes.xml` | the footnotes (a note of blocks maps to a note of several paragraphs, which Word supports) |
| `word/header1.xml`, `footer1.xml` | the running head and foot |
| `word/media/*`, `word/_rels/document.xml.rels` | the pictures and the links |
| `word/fontTable.xml`, `word/settings.xml` | the fonts used, the language, `updateFields` |
| `docProps/core.xml`, `app.xml` | title, author, dates (fixed by `SOURCE_DATE_EPOCH`, so the output is reproducible, as for PDF) |

Fonts are **named, not embedded** (embedding is an option for later). The default theme names the fonts that Word has everywhere (Cambria, Calibri, Consolas) with the Noto families as the second choice.

## 4. What each element becomes

| AsciiDoc | WordprocessingML |
| :--- | :--- |
| document title, headings | the styles `Title`, `Heading1`..`Heading6`; section numbers are text, or a multilevel list (open question 4) |
| paragraph | `Normal` (or `BodyText`); inline marks are runs (`w:b`, `w:i`, `w:vertAlign`, `w:rFonts` for monospace, `w:shd` for a mark) |
| lists | `numbering.xml`: one abstract definition each for bullets, numbers (the styles of `listmarks.go`) and callouts; nesting is `w:ilvl`; description lists are a paragraph with a bold run and an indented one |
| table | `w:tbl` with `w:tblGrid`; spans are `w:gridSpan` and `w:vMerge`; the header row is `w:tblHeader` (it repeats); widths and alignment from the cols and the attributes |
| image, figure | `w:drawing` inline, with `descr` (the alt text), a caption paragraph in the style `Caption` with a `SEQ Figure` field, so that Word can list and renumber it |
| listing, literal | paragraphs in the style `Code` (monospace, shaded, no wrapping change) |
| admonition, sidebar, example, quote | a paragraph style with a left border and a shade (`Admonition`, `Quote`), or a one-cell table when it holds blocks that a paragraph cannot (a list, a table) |
| footnote | `w:footnoteReference` and a part `footnotes.xml`; the block extension `[footnote#id]` is several paragraphs |
| xref, anchor | `w:bookmarkStart` on the target and `w:hyperlink w:anchor` on the reference; a reference with generated text is a `REF` field |
| table of contents | a `TOC \o "1-3" \h` field, with the entries filled when aldvs has them, and `updateFields` so that Word refreshes the page numbers on opening (open question 3) |
| index | `XE` fields at the terms and an `INDEX` field |
| `lof::[]`, `lot::[]` | `TOC \c "Figure"` and `TOC \c "Table"` fields |
| `pagebreak-odd::[]` | a section break of the type `oddPage` (Word's own) |
| page break, thematic break | `w:br w:type="page"`; a paragraph with a bottom border |
| formulas | Office Math, `m:oMath`, made from the MathML that aldvs already makes (open question 2) |
| icons, emoji | the character if the font has it, else a picture |
| running head and foot | `header1.xml` and `footer1.xml` with `PAGE` and `NUMPAGES` fields; the zones as a three-stop tab |
| `lang` | `w:lang` in the styles and in the runs of another language; `settings.xml` `themeFontLang` |
| right to left | `w:bidi` on the paragraph, `w:rtl` on the runs of a right-to-left script, `w:bidiVisual` on tables, `w:rtlGutter` and mirrored indents: Word does the layout, so none of the mirroring of the PDF renderer is needed |

## 5. The theme

The same pack format (`aldvs-themes.md`) with a top-level section `docx:`, next to `pdf:`. It is flat and small: `page.size`, `page.margin`; `font.body`, `font.heading`, `font.mono`, `font.math`, `font.size`, `font.embed`; `code.highlight`; `colour.*` (heading, link, caption, quote-bar, the backgrounds of code, sidebar and example, the five admonition bars; a value is `#rrggbb` or a colour of the theme); `header.*` and `footer.*` zones (`left`, `centre`, `right`, with `{title}`, `{author}`, `{page}`, `{pages}`); `running.skip-first-page` and `running.mirror`. A key that is not in the list is an error that names the list. A theme without a `docx:` section gets the default look, so every theme works for every format.

The key may name a **Word template** instead: `docx: style.dotx` (`aldvs-themes.md`, "One style file for each renderer"). The file then takes from the template its **styles** (the template's `Heading1`, `Quote` and so on replace the ones aldvs writes; a style the template lacks, such as `Listing` or the admonitions, is added from the theme keys and the defaults), its colour and font **theme** (`theme1.xml`), and the **page** (size and margins) of its last section, unless `-O page-size=` asks for another. It does not take the template's headers, footers, numbering, settings or document text. A person designs the look in Word and saves it as a `.dotx`; the style ids aldvs uses are those of Word's built-in styles where there is one (`Heading1`..`Heading6`, `Title`, `Subtitle`, `Quote`, `Caption`, `TOC1`..`TOC5`, `FootnoteText`, `Header`, `Footer`, `Hyperlink`, `ListParagraph`) and `Listing`, `Sidebar`, `Example`, `AdmonitionNote` etc., `BlockTitle`, `TableText`, `AsciiDocTable` for the rest, so a template that defines these gets them used. The manual lists the keys.

## 6. Accessibility

Headings are styled headings; tables have a header row; pictures have `descr`; the document has a title in `core.xml`; the language is set. Word reads these into its accessibility checker. There is no PDF/UA equivalent to check against here, so the checks are the structural ones above.

## 7. Where it goes in the code

| Where | Change |
| :--- | :--- |
| `pkg/render/docx` (new) | `Renderer`, the package writer, one file for each family of elements; the walk is the one of `pkg/render/pdf` (`walkBlocks`) |
| `pkg/render/docx/omml` (new, if question 2 is yes) | MathML to Office Math |
| `internal/renderers` | register `docx` |
| `pkg/theme` | read the `docx:` section |
| `internal/command/document` | `-b docx`, `.docx` as the output extension (nothing else) |
| docs | the manual: a chapter; the README line; known limitations |

## 8. Tests

- The package opens: the zip has the parts, every part is well-formed XML, every relationship target exists, every `w:styleId` used is defined, the footnote ids match.
- A golden `document.xml` for a small document of each element.
- The showcases (`book.adoc`, `article.adoc`, `article-rtl.adoc`) convert with no diagnostic that the PDF renderer does not also give.
- With LibreOffice at hand (`ALDVS_SOFFICE`, as for veraPDF), the output converts to PDF without error, in the continuous integration job only: it is not a dependency of the tests.
- Reproducibility: the same input and `SOURCE_DATE_EPOCH` give the same bytes.

## 9. To be decided

1. **Own writer, or a library.** Recommended: own writer, no dependency. The subset needed is small and the parts are plain XML; a library (for example `unidoc` is commercial, `gooxml` is not maintained) is a risk for a format the project then depends on.
2. **Formulas.** Recommended: Office Math from the MathML aldvs makes. It is the only form that Word can edit; the cost is a converter of presentation MathML (fractions, scripts, radicals, n-ary operators, matrices, accents, the `\ce` output) of some hundreds of lines. The alternative is a picture (SVG with a PNG fallback), which is cheap and not editable. Start with pictures and move to Office Math when the rest is done?
3. **Page numbers in the table of contents and the index.** Word computes them, aldvs cannot. Recommended: write the fields with entries but no page numbers, and set `updateFields` so that Word asks to update on opening. The prompt is a nuisance; the alternative is to leave the table to the author.
4. **Section numbers.** Recommended: text in the heading (`1.2 Title`), as the PDF does, so that cross-references and the contents agree; the multilevel list is the Word way and renumbers when a section is moved.
5. **Fonts.** Named (Cambria, Calibri, Consolas), or the Noto ones embedded (odttf, obfuscated, +1.5 MB)? Recommended: named, with a theme key to embed.
6. **First version's scope.** Recommended order: container, styles, headings, paragraphs, inline marks, lists, links and bookmarks; then tables, images with captions, footnotes; then the contents, index, lists of figures and tables, headers and footers; then formulas; then right to left and the extensions.
7. **Compatibility target.** Recommended: Word 2013 and later (`w14` not needed), LibreOffice 7 and later.
