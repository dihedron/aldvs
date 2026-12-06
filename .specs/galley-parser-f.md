# galley: parser slice F, leftovers from the comparison

- **Document version:** `0.1.0`
- **Status:** Draft; extends `galley-parser-d.md` and `galley-inline-2.md`.

## 1. Scope

The differences with Asciidoctor.js that the comparison (`tools/compare`) still shows, in the order of how many files they touch. The HTML renderer and the resolver are later slices.

- **F-1 Level-0 headings.** In a book (`doctype=book`) a `=` heading after the header is a part; outside a book it is a level-1 section (already so). Check both cases against the 12 files that differ and fix the rule that is wrong.
- **F-2 Description lists.** The edge cases the comparison lists (items with an empty term, nested `::` and `;;` markers, a list that follows a paragraph without a blank line, items with a block attached by `+`).
- **F-3 Stem blocks.** `[stem]`, `[latexmath]` and `[asciimath]` on a `++++` block give a `BlockNode` named `stem` with the notation as an attribute; the lines are kept as written.
- **F-4 Smart quotes.** `"`text`"` and `'`text`'` give curved double and single quotes; the match follows the constrained rules of `inline`.
- **F-5 Inline `kbd:[]`, `btn:[]`, `menu:[]`.** Read when the `experimental` attribute is set; otherwise they stay text.
- **F-6 Two table shapes** that the comparison shows (`1x6` against `2x3` and `3x2`): find the cause and fix it.

## 2. Acceptance

PF-1 each item has a test written before the code; PF-2 the comparison reports a higher count of files with the same structure and text, and no file that agreed before disagrees; PF-3 coverage on touched code is 80% or more; PF-4 the fuzz targets still pass.
