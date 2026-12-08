# galley: mathematics in the PDF renderer

Status: plan. M1 (font and elements) and M2 (TeX to MathML) are built; M4 (AsciiMath) is built; M3 is built for LaTeX: inline and display formulas, the `Formula` tag, `pdf.math`. Equation numbers, line breaking in inline math and the PDF/A check are left, and AsciiMath (M4) and what follows (M5).

## What exists

- A layout engine for mathematics, `pkg/typeset/frontend/math`, driven by the OpenType MATH table of a font: fractions, radicals, scripts, limits, accents, fences, stretchy operators, TeX spacing and styles.
- `pkg/typeset/frontend/math/mathml` reads MathML into the atoms of that engine. It covers `math`, `mrow`, `mi`, `mn`, `mo`, `msup`, `msub`, `msubsup`, `mfrac`, `msqrt`, `mroot`, `munder`, `mover`, `munderover` and `semantics`.
- Latin Modern Math, in the binary: package `pkg/typeset/frontend/math/mathfont`.

## What is missing

1. A reader of TeX math that gives MathML (or atoms).
2. MathML elements the reader needs: `mtable` with `mtr` and `mtd` (matrices, `cases`, `align`), `mtext`, `mspace`, `mstyle`, `menclose`, `mpadded`, `mphantom`, `mfenced`.
3. A math font in the binary: an OpenType font with a MATH table. Candidates: Latin Modern Math (GUST Font License, a free license like the OFL) and STIX Two Math (OFL). Either is about 0.5 to 1 MB.
4. The renderer part: `*ast.Stem` and the stem blocks become math lists, set inline or as display (centred, with the spacing of a block), tagged `Formula` in PDF/UA with the TeX source as the alternative text, and embedded as text in PDF/A.
5. AsciiMath (`stem:[...]` when `:stem:` is `asciimath`, the default of AsciiDoc).

## Existing Go projects

Searched on 2026-12-07. Only the TeX to MathML step exists; no project lays out the formulas as galley needs, so the engine stays ours.

| Project | Licence | State | Verdict |
|---|---|---|---|
| github.com/Wyatt915/treeblood | MIT | last push March 2026, 17 stars; tokenizer and parser, macros, environments, `mhchem` | best candidate for step 1 |
| github.com/polestorm/gomathgo | Apache-2.0 | pushed December 2026, no release yet, 0 stars | watch; not a base to build on before a tagged release |
| git.sr.ht/~mekyt/latex2mathml | not checked | port of the Python library, no tags, about 2 years old | too small |
| github.com/boxesandglue/glu/markdown/texmath | MIT | a small subset of TeX math | too small; same origin as this code |
| github.com/arnodel/asciimath | Apache-2.0 | scanner and parser, last change 2019 | no generator of MathML; only a start for AsciiMath |

## Plan

Slices in order; each has its tests first and at least 80 per cent patch coverage.

- **M1: the font and the bridge.** Embed a math font (licence in `NOTICE.md` and in the font directory). Add `mtable`, `mtext`, `mspace`, `mstyle`, `menclose`, `mphantom` to the `mathml` package, with the engine support each one needs (a table of rows and columns, text in the text font, fixed spaces).
- **M2: TeX.** Take `treeblood` as a dependency for TeX to MathML (MIT, pure Go, one external module). If its output needs a repair we cannot send upstream, keep a small patch layer in `pkg/render/pdf/math`, not a fork. Acceptance: a corpus of formulas (the quadratic formula, an integral with limits, a matrix, `cases`, an aligned set of equations, sums with limits, accents, Greek letters, `\text`) lays out without a diagnostic, and a visual check against a TeX rendering of the same corpus.
- **M3: the renderer.** `Stem` inline and block; display math centred with an equation number when the block has an `id` or `:eqnums:` is set; baseline aligned in the line; line breaking after a relation or binary operator in inline math; PDF/UA `Formula` tag with alternative text; veraPDF clean for `pdfua=1` and `pdfa=3b`. A formula that does not parse is reported (`pdf.math`) and its source is shown as before.
- **M4: AsciiMath.** A small converter from AsciiMath to MathML (the grammar is short: symbols table, `/` fractions, `^` and `_`, `sqrt`, `(...)` groups, matrices `[[a,b],[c,d]]`), tested against the examples of the AsciiMath reference. Start from the symbol table of `arnodel/asciimath` only if its licence and quality hold after a read.
- **M5: later.** `\newcommand` macros through document attributes, chemistry (`mhchem`), numbering and cross-references of equations (`\eqref` as `<<id>>`).

## Risks

- `treeblood` has no tagged release and one maintainer; pin a commit, run its tests in our CI, and keep the corpus of M2 as the guard.
- Its MathML uses `mtable` and `menclose` for environments: M1 must land before M2 shows anything but simple formulas.
- Font size grows the binary by about 1 MB.
