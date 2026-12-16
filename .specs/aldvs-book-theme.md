# Book theme features: what the PDF theme needs to reproduce a trade-book look

Status: draft, awaiting approval. Source: backlog item B-54, found while building the `oreilly` theme (repo `aldvs-themes`).

## Goals

- A pack can reproduce the look of a technical trade book (O'Reilly style) in the PDF output with theme keys only, no code changes per theme.
- Every new key is optional. A theme that does not set one renders as before (the `default` theme sets each new key to the old behaviour).
- aldvs is pre-1.0: no compatibility shim is kept for keys that change shape.

Non-goals: Word and HTML parity (each chunk says whether the other renderers are touched; none is, unless stated), a CSS-like layout engine, new fonts.

## Features and keys

All keys sit under `pdf:` in the theme, with `color` accepted for `colour` as everywhere.

| # | Feature | Keys | Rule |
|---|---|---|---|
| F1 | Own padding for code and sidebar | `block.code.padding`, `block.sidebar.padding` | A `Length` of 0 or more. Left out: the value of `block.padding`, as now. |
| F2 | Tables with rules only | `block.table.frame` (`all`, `ends`, `sides`, `none`), `block.table.grid` (`all`, `rows`, `cols`, `none`), `block.table.caption.align`, `block.table.caption.style` (`italic`, `bold`, `normal`) | Theme defaults for the `frame` and `grid` attributes of a table (the attribute wins). Rules only is `frame: ends`, `grid: rows`. The title of a table is set above it by default; its align and style become theme keys. Added later: `block.table.caption.position` and `block.image.caption.position` (`above` or `below`) put the caption of a table (default above) or a figure (default below) on either side. |
| F3 | Numbering per chapter | `caption.numbering`: `document` (default), `chapter`; `caption.separator` (default `.`; the book uses `-`) | With `chapter`, figures, tables, examples and listings count again at each level-1 section that is a chapter, and read `Figure 1-1`. Before the first chapter they keep the plain document count (`Figure 1`). |
| F4 | Running head and foot on opener pages | `header.first-page`, `footer.first-page`: `show` (default), `hide`; tokens `{chapter-number}` and `{chapter-title}` | Today the foot of a chapter opener shows the previous or an empty section title. `hide` blanks the line on the first page of a chapter and on the title page. |
| F5 | Mirrored margins | `page.margin.inner`, `page.margin.outer` (alternative to `left`/`right`) | Both are set or neither; they replace `left` and `right`. The side of a page (also for the recto and verso zones of the running lines and for `start: recto`) is the parity of its place in the count of pages that have a folio: covers and the title page are not counted, the front matter is. On recto pages inner is the left margin; on verso, the right. |
| F6 | Front matter folios | `page.numbering.front`: `arabic` (default), `roman`, `none` | Pages before the first chapter use the style; the first chapter restarts at 1 in arabic. `{page-number}` follows. |
| F7 | Chapter opener | `block.heading.chapter.label` (`"CHAPTER {n}"`, empty: no label), `block.heading.chapter.label-font`, `-size`, `-color`, `block.heading.chapter.drop` (space dropped from the page top), `block.heading.chapter.start`: `any` (default), `recto` | A chapter is a level-1 section of a `book` doctype (and of `:sectnums:` with parts off otherwise: to settle in review). `recto` inserts one blank page when needed. |
| F8 | Admonition icons | `block.admonition.note-icon`, `tip-icon`, `important-icon`, `warning-icon`, `caution-icon`: a Font Awesome Free icon name | Set before the label, in the colour and size of the label. An unknown name is an error naming the key. (Flat keys: `note` and `tip` are colour keys in the loader, so a nested map would clash.) Done. |
| F9 | Two-column index | none | Checked: the PDF renderer has no column support. Moved to its own spec, `aldvs-columns.md`, in the backlog (B-55). |
| F10 | Fixes after the 0.18.0 showcase | `block.table.header-align` (`column` default, `left`, `center`, `right`); `page.cover-fit` (`contain` default, `cover`) | Header cells take one alignment for all columns when set, so that a table with no column rules reads. A contained cover is centred, not set at the left. Without a glyph in the theme fonts (arrows, nested bullets) the built-in Noto Sans Mono backs every font family up. A long unbreakable word has a break point every few letters, so the line before it stays justified. A drop cap is sized by the cap heights of its font and the text and stands on the baseline of its last line. The caption of a table is aligned against the table (a narrow or floated table has it on its own edge), as a figure's is against the picture. An `image::` macro in an `a|` cell is set inside the cell. In SVG, `dominant-baseline` (central, middle, edges) places text, so Mermaid labels are centred in their boxes; the extension and state-barb arrowheads touch their boxes. |

Decisions: a chapter is a level 1 section that is not front matter (styles `preface`, `dedication`, `abstract`, `colophon`), confirmed; F8 is in; F9 is out, in its own spec.

## Threat model

Inputs are theme packs and documents, which may come from a remote `themes.json` (see `aldvs-remote-themes.md`): untrusted.

| ID | Threat | Mitigation |
|---|---|---|
| T1 | Denial of service: huge or negative lengths (`padding`, `drop`) make a box wider than the page or loop the layout | Validate in `Theme.validate`: padding and drop 0 or more and less than the page content size; reject otherwise with the key name. |
| T2 | Denial of service: `start: recto` or blank-page insertion in a loop | At most one blank page per chapter; covered by a test with 1000 chapters in a fuzz run. |
| T3 | Injection through the label template (`CHAPTER {n}`) | Only `{n}` and `{title}` are substituted; the result is typeset as plain text, never parsed as markup. Unknown tokens are an error in `theme check`. |
| T4 | Reading files outside the pack through the icon key (F8) | The icon is a role name of the icon font, not a path. |
| T5 | Mirrored margins give negative content width | `validate` requires inner + outer less than the page width minus 50 mm. |
| T6 | Pack looks different on verify than on render (mirroring depends on page parity) | Parity is fixed by the physical page number, counted from the first page, not by the folio. |

No secrets and no network access are added.

## Acceptance criteria

1. Each key: a unit test that sets it and checks the rendered PDF (text extraction, or the layout structures the other tests use); a test that leaving it out gives the previous output byte for byte.
2. `theme check` accepts the new keys and rejects wrong values with the key name in the message; `theme show` lists them.
3. Fuzz: the theme YAML decoder with the new keys (`FuzzThemeLoad` extended).
4. A golden sample, `testdata/book/sample.adoc` compiled with a book theme fixture, passes `pdftotext` checks: `CHAPTER 1` present, `Figure 1-1`, roman folios `i`, `ii`.
5. Coverage 80% or more on the touched code, per chunk.
6. Docs: `aldvs-themes.md` key tables, the manual (`docs/`), `aldvs theme init` template comments, and the backlog (B-54 moved to Done with the version).

## Delivery

Chunks as in `aldvs-book-theme-plan.md`. After the last chunk, a new version of the `oreilly` theme (`v1.1.0`) is published in `aldvs-themes`.
