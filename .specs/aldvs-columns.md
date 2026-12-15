# Columns: the index, and later any text, set in more than one column in the PDF

Status: approved by the owner on 2026-12-15 and built for the index: the `[index]` section and the `index::[]` macro, the column rule, right to left. Backlog B-55. Origin: the index of trade books is set in two columns; the PDF renderer sets everything in one (found while building the `oreilly` theme, B-54 / `aldvs-book-theme.md` F9).

## Goals

- The index section (`[index]`) of a PDF can be set in 2 or more columns, chosen by the theme.
- Columns balance on the last page of the section, and break between pages like text.
- A theme that does not ask for columns renders as before.

Non-goals (first version): columns for the body text, column rules in the middle of the page, different column counts within one page, Word and HTML (HTML can use CSS `column-count` in a theme's stylesheet).

## Keys

| key | meaning |
|---|---|
| `pdf.index.columns` | number of columns, 1 (default) to 4 |
| `pdf.index.column-gap` | the room between columns; 6mm when left out |
| `pdf.index.column-rule` | `width` and `color` of a line in the middle of the gap; width 0 (the default): none |

## Design as built

The layout is not changed: the builder packs the entries itself (`columns.go`). It makes each entry at the width of a column, shares the entries out over pages of n columns in reading order (a head letter stays with the entry after it), balances the last page by bisection (12 steps), and puts each page into one full-width block. The first page's columns are as tall as the page less the heading, which is a block of its own on a page of its own. The macro `index::[]` begins a page and uses the full height. A right to left document puts the first column on the right and the entries' indent at the right edge.

## Design sketch (the first idea)

The flow layout (`pkg/typeset/flow`) breaks a list of blocks into pages of one area. A column set is a run of blocks that is laid out in an area of width `(W - (n-1) * gap) / n` into a tall strip, then the strip is cut into pages of n columns:

1. Lay the run out in the narrow width, with the page height, so that it breaks into column-sized pieces (the existing `Layout` on a sub-area).
2. Fill column 1, then 2, up to n, of each page; the pieces are placed side by side with a horizontal shift of `i * (colW + gap)`. `Placement` gets no new field: the shift goes in the area of the placement or in the content's `ShiftX`.
3. On the last page, balance: find the least height at which the remaining pieces fit in n columns (bisection on the height, a few layouts).
4. Heading of the index section spans all columns (set before the run, in the full width).

Index entries are already blocks, one per entry, so they break cleanly between columns. A group heading (a letter) must stay with the entry after it (KeepWithNext already exists).

## Threat model

Inputs are a theme and a document, possibly untrusted.

| ID | Threat | Mitigation |
|---|---|---|
| C1 | Denial of service: huge column count or gap makes the column width zero or negative | validate: 1 to 4 columns, and the column width at least 30mm, else an error naming the key |
| C2 | Denial of service: balancing loops without end | bisection with a fixed number of steps (10); each step is one layout of the run, bounded by the existing page limit |
| C3 | Text lost or doubled at a column break | acceptance test below: every entry of the index appears exactly once in the text of the PDF |

## Acceptance criteria

1. An index of 200 entries in 2 columns: every entry once; two columns side by side on a page (word positions from `pdftotext -bbox`); the last page balanced (the two columns differ by at most one entry).
2. `columns: 1` or no key: byte-identical output to today.
3. Wrong values rejected by `theme check` with the key name.
4. Fuzz: the layout of a run in n columns with random block heights never loses a block.
5. Coverage 80% or more on the touched code; the manual and the theme spec are updated.

## Open points

- Is a second use (the body text of a section, a glossary) wanted, so the run is a general block (`[.columns]`) rather than index only?
- Right to left documents: the first column is on the right.
