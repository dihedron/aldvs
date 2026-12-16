# Mermaid text on aldvs's shaper: one text engine instead of two

Status: approved by the owner on 2026-12-16 with option (a), and built on branch `mermaid-fork`: all 240 golden widths and every corpus view box are identical to those of the old engine; `pkg/text/linebreak` passes the Unicode 17 conformance tests (LineBreakTest, GraphemeBreakTest, WordBreakTest) at 97.6% coverage. Origin: audit of `internal/mermaid` on 2026-12-16 (finding 6); backlog B-52. Depends on `.specs/aldvs-mermaid.md`.

## Problem

`internal/mermaid/text` measures the labels of a diagram with mermaid-go's copy of go-text/typesetting (`internal/mermaid/internal/typesetting`, 71,315 lines: `font` 26k, `harfbuzz` 23k, `fontscan` 10k, `unicodedata` 3.5k, `language` 3.3k, `shaping` 2.7k, `bidi` 1.4k, `segmenter` 1.2k). The PDF renderer then draws the same labels with aldvs's own shaper, `pkg/text/textshape/ot`, a HarfBuzz port of the same lineage. Two engines measure the same text:

- a label measured by one and drawn by the other can come out wider than its box when the two disagree (kerning, ligatures, fallback faces, variable-font instances);
- 71k lines are compiled, lint-excluded and unaudited, and they are the only user of `golang.org/x/image` (18 MB of module, used for `math/fixed` and TIFF bitmaps);
- the copy carries its own fix of `setDigest.addRange`, which aldvs must keep in step by hand.

## Goals

- `internal/mermaid/text` measures with `pkg/text/textshape/ot`, the shaper that draws the text.
- `internal/mermaid/internal/typesetting` is deleted, and `golang.org/x/image` leaves `go.mod`.
- Diagrams look the same: sizes of boxes within 1% of today's for Latin text, the same wrapping.

Non-goals: new text features (bidi in labels, vertical text), changing how the PDF renderer draws diagram text.

## What `text` uses today

| Need | Today | After |
|---|---|---|
| Parse a font, its upem, ascent, descent, x-height | `font`, `font/opentype`, `tables` | `ot.ParseFont`, `ot.NewFace`, `Face.Upem`, `Face.Ascender`, `Face.Descender`, `Face.XHeight` |
| The `wght` range of a variable font, and an instance at a weight | `tables.ParseFvar`, `font.Face.SetVariations` | `Face.FindVariationAxis` (tag `wght`) and `Shaper.SetVariation` (avar 2, gvar, HVAR are supported) |
| A run's advance width at a size | `shaping.HarfbuzzShaper` with `fixed.I(upem)` | `ot.Shaper.Shape` on a `Buffer`, advances in font units scaled by size / upem: no `fixed` |
| Which face covers a rune (fallback per character) | `font.Face.NominalGlyph` | `Face.Cmap()` |
| Script and direction of a run | `language`, `di` | the script detection `ot` does on its buffer; labels stay left to right, as today |
| Line break opportunities (UAX #14) for `Wrap` and `render/label.go` | `segmenter` (with `internal/unicodedata`) | see below |

## Line breaking

aldvs has no UAX #14 segmenter of its own (its paragraphs break with Knuth-Plass over nodes; `clipperhouse/uax29` covers graphemes and words, not line breaks). The `segmenter` package (1,208 lines plus 3,532 lines of Unicode tables in `internal/unicodedata`, and `language` for one type) is the only part of the copy still needed.

Decision to take: **(a)** move `segmenter` and the tables it needs into `pkg/text/linebreak` (about 4.7k lines; owned and lint-clean like the rest of `pkg/text`; aldvs can later use it too), or **(b)** keep them in `internal/mermaid/internal/linebreak`. Proposed: (a), since a correct UAX #14 is useful beyond diagrams; the tables are generated, so the generator or its source (Unicode 15.1 data files) comes along.

## Design

1. `text.Fonts` keeps its API (`NewFonts`, `Add`, `Fallback`, `Width`, `Runs`, `Extents`, `XHeight`, `Wrap`), so neither `render` nor the diagram packages change.
2. `Add` parses with `ot.ParseFont(data, i)` for each face of a collection and reads the `wght` range with `Face.FindVariationAxis`.
3. `faceFor` makes an `ot.Shaper` per face and weight (`SetVariation("wght", w)` when the font has the axis), cached as today.
4. `runs` splits a string by the face that covers each rune (as today), shapes each run with `Shaper.Shape` (features: kern, liga, as browsers default), and sums the advances × size / upem; the 1/64 px rounding of `Width` stays.
5. `Wrap` and `render/label.go` take break opportunities from `pkg/text/linebreak`.
6. Delete `internal/mermaid/internal/typesetting`, `golang.org/x/image` from `go.mod`, the lint exclusion of M12 in `.golangci.yml`, `licenses/mermaid-go/go-text-typesetting-LICENSE` if no go-text code remains (it stays with (a) if the segmenter keeps go-text's licence: Unlicense or BSD-3-Clause, so the file moves next to `pkg/text/linebreak`).

## Threat model

Fonts come from aldvs (embedded Noto Sans) or, in a later version, from a theme; diagram text comes from documents, possibly hostile.

| ID | Threat | Mitigation |
|---|---|---|
| X1 | A different shaper changes widths, so labels overflow boxes or wrap differently (silent regression) | golden test: the widths of a fixed list of labels (Latin, accents, CJK fallback, emoji, bold, italic) at 3 sizes within 0.5% of today's; the corpus smoke test compares each diagram's view box with today's within 1% |
| X2 | Denial of service: very long labels shaped again and again | the width cache stays (key: text and style), bounded by the 64 KiB per diagram limit of the PDF renderer; a benchmark of `Width` cached and uncached, before and after |
| X3 | Crash in the shaper on a hostile string (unpaired surrogates, huge runs of combining marks) | `ot` is the shaper aldvs already runs on all document text; `FuzzRender` exercises it through labels; `mermaidRenderSafe` still recovers |
| X4 | Line breaking changes (a different UAX #14 version) | (a) moves the same code and tables: no change; a test on the corpus wraps of today (`Wrap` on 200 labels at 3 widths) |
| X5 | Licence of the moved segmenter forgotten | its licence file moves with it; `NOTICE.md` names it |

## Acceptance criteria

1. `internal/mermaid/internal/typesetting` and `golang.org/x/image` are gone; `go build ./...`, `go test ./...`, `make lint`, `make vuln` pass; `go mod why golang.org/x/image` says it is not needed.
2. X1 and X4 golden tests pass; the showcase book's diagram pages look the same by eye (pages 26 to 28 of the oreilly showcase, and the mindmap and kanban test page).
3. `BenchmarkWidth` uncached is not slower than today by more than 20%. **Not met:** 3.6 µs before, 22 µs after (cached: 40 ns, unchanged). The time is in `ot.Shaper.Shape`, which builds its feature plan (`categorizeFeatures`, `featureLookupsForBuffer`) on every call where go-text kept a plan cache; a diagram of a few hundred labels takes some tens of ms more. Accepted for this change; the plan cache is backlog B-56, which speeds up all of aldvs's text, not only diagrams.
4. Coverage of `internal/mermaid/text` (and of `pkg/text/linebreak` with (a)) is 80% or more.
5. `.specs/aldvs-mermaid.md` lists the change; `NOTICE.md`, `licenses/`, `internal/mermaid/README.md` and B-52 are updated.

## Open points

- (a) or (b) for the segmenter.
- Whether the PDF renderer could then hand its own `ot.Face` objects to `text.Fonts` (one parse of Noto Sans instead of two): a small follow-up once the swap is done.
