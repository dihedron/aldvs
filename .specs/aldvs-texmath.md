# aldvs: our own TeX to MathML converter

- **Document version:** `0.1.0`
- **Status:** Approved by the owner on 2026-12-11 ("proceed with the harness and treeblood").
- **Replaces:** `github.com/wyatt915/treeblood` (MIT), today built from the fork `github.com/dihedron/treeblood` through a `replace` in `go.mod` (backlog B-38).

## 1. Goal

`mathtex.ToMathML(tex, display, macros)` turns the TeX of a formula into MathML for every renderer: the PDF engine reads it (package `mathml`), the HTML renderer writes it into the page, the Word renderer converts it. Today treeblood does the conversion. It is replaced by a converter of our own, in `pkg/render/pdf/mathtex`, with the same function and the same contract, so no caller changes.

## 2. How it is written: from the behaviour, not from the code

The converter is written from what TeX and LaTeX (with amsmath, amssymb, mathtools and mhchem) mean and from the MathML Core and MathML 3 specifications. treeblood's source is not read and nothing of it is copied: it is used only as a black box, by giving it formulas and reading the MathML it gives back (section 6). Its test files are not used either: the corpus is our own.

## 3. Contract

- **Input:** the TeX of one formula without its delimiters; `display` chooses `display="block"`; `macros` maps a name without its backslash to a body with `#1`...`#9` (as `Newcommand` reads them from the document's attributes).
- **Output:** one `<math xmlns="http://www.w3.org/1998/Math/MathML">` element, with `display="block"` when asked, well-formed XML, with no `<semantics>` and no `<annotation>`.
- **Errors:** an empty formula is an error (as today). A command the converter does not know is shown as `<merror><mtext>\name</mtext></merror>` in place, and the rest of the formula is set, as treeblood does now; the conversion does not fail. Unbalanced braces, an `\end` with no `\begin` and the like are read as leniently as TeX would allow and never stop the document.
- **Determinism:** the same input gives the same bytes (treeblood's attribute order changes from run to run; ours does not).

## 4. The TeX it reads

The corpus (`testdata/corpus.tex`) is the list of what must work. It covers, at least:

1. Letters, digits (a number such as `3.14` or `1{,}000` is one `<mn>`), Greek (lower, upper, `var` forms), symbols of ordinary, binary, relation, arrow and punctuation class from LaTeX, amssymb and mathtools, negated relations and `\not`.
2. Sub- and superscripts, primes (`x'`, `x''`, `x'^2`), pre-scripts (`{}^{14}C`).
3. `\frac`, `\dfrac`, `\tfrac`, `\cfrac`, `\binom`, `\dbinom`, `\tbinom`, `\genfrac`, `\over`, `\atop`, `\above`, `\choose`; `\sqrt` with and without index.
4. Large operators and their limits, `\limits`, `\nolimits`, `\substack`; named functions (`\sin`, `\lim`, `\arg`...) and `\operatorname`, `\operatorname*`, `\mathop`; `\bmod`, `\pmod`, `\mod`.
5. Delimiters: `\left`, `\middle`, `\right`, `\big` and its family, and fixed delimiters, which do not stretch.
6. Accents (`\hat` ... `\widetilde`, `\vec`, `\dot`, `\ddot`, `\dddot`, `\mathring`), over and under lines, braces and arrows, `\overset`, `\underset`, `\stackrel`, extensible arrows (`\xrightarrow` and kin).
7. Fonts: `\mathbf`, `\mathit`, `\mathrm`, `\mathsf`, `\mathtt`, `\mathbb`, `\mathcal`, `\mathscr`, `\mathfrak`, `\mathnormal`, `\boldsymbol`, `\bm`, `\pmb`; text: `\text`, `\textrm`, `\textbf`, `\textit`, `\texttt`, `\mbox`, with `$...$` inside.
8. Space: `\,` `\:` `\;` `\!` `\ ` `~` `\quad` `\qquad` `\enspace` `\thinspace` `\medspace` `\thickspace` `\negthinspace` `\hspace` `\kern` `\mkern` `\mspace`; `\phantom`, `\hphantom`, `\vphantom`, `\smash`, `\llap` and kin.
9. Styles and colour: `\displaystyle` and kin, `\color`, `\textcolor`, `\boxed`, `\cancel`, `\bcancel`, `\xcancel`.
10. Environments: `matrix` and its bracketed forms, `smallmatrix`, `cases`, `dcases`, `rcases`, `aligned`, `alignedat`, `align`, `align*`, `gather`, `gathered`, `split`, `multline`, `equation`, `array` with its column spec and `\hline`, `subarray`; `\tag`, `\notag`, `\nonumber`, `\label` (the label is dropped: the renderer numbers equations).
11. Macros: the document's `\newcommand`s (the `macros` argument) and `\newcommand`, `\renewcommand`, `\def` inside a formula.
12. Chemistry: mhchem's `\ce` for formulas, charges, isotopes, states, bonds, stoichiometry, reaction arrows with text above and below, and `\pu` for units.
13. Unicode letters and symbols written as themselves (`αβγ`, `≤`, `ℝ`).

What the corpus does not hold is not promised; a command found missing later is added to the corpus first, then to the converter.

## 5. The MathML it writes

MathML Core is the target, for browsers and for our engine alike: `<mi>`, `<mn>`, `<mo>`, `<mtext>`, `<mspace>`, `<mrow>`, `<msub>`, `<msup>`, `<msubsup>`, `<munder>`, `<mover>`, `<munderover>`, `<mmultiscripts>`, `<mfrac>`, `<msqrt>`, `<mroot>`, `<mtable>`, `<mtr>`, `<mtd>`, `<mstyle>`, `<mpadded>`, `<mphantom>`, `<menclose>` (read by our engine and by Firefox), `<merror>`. Where treeblood and TeX disagree, TeX wins (a fixed `\{` does not stretch, `\int` keeps its limits at the side in a display); every such difference is listed in the harness with its reason (section 6).

## 6. The harness

A test in `pkg/render/pdf/mathtex` compares, for every formula of the corpus, the new converter with treeblood.

1. **Corpus:** `testdata/corpus.tex`, one formula per line, written for aldvs; it holds every formula of the repository's documents too.
2. **Reference:** `testdata/reference.mml`, treeblood's MathML for each formula, tidied (below), recorded with `go test -run TestHarness -record` while treeblood is still a dependency. When treeblood is gone, the file stays: it is the reference from then on.
3. **Tidying** before comparing: no `<semantics>` and `<annotation>`; attributes sorted; the `style` of `font-feature-settings` dropped (an instruction to browsers about dotless letters); an `<mrow>` with one child replaced by the child; spaces between elements dropped; `&#160;` and the no-break space written alike.
4. **Two comparisons:** the tidied MathML; and the layout: both MathML set by our engine with Latin Modern Math, the glyphs and their positions compared exactly.
5. **Accepted differences:** `testdata/accepted.txt` lists, by formula, each difference that is intended, with one line of reason (for example "treeblood shows \operatorname as an error"). The test fails on a difference not listed, and on a listed formula that no longer differs, so the list stays true.
6. **Report:** a failing run prints, per formula, both versions, so a difference is read at once.

## 7. Threat model

The TeX comes from documents, which may come from anyone: the converter must not be a way to stop or exhaust the program.

| Threat | Guard |
| --- | --- |
| T-1 A long formula | At most 64 KiB of TeX; longer is an error. |
| T-2 Deep nesting (`{{{...}}}`, `\frac{\frac{...}}`) that overflows the stack | At most 64 levels of groups and arguments; deeper is shown as an error in place. The engine's reader allows 256 elements of depth. |
| T-3 Macros that expand without end (`\def\a{\a\a}`, a `\newcommand` that calls itself) | At most 10,000 macro expansions and 100,000 tokens produced by expansion in one formula (a count of expansions bounds recursion as well as a depth would, and is simpler to keep). |
| T-4 Output much larger than the input | At most 1 MiB of MathML; larger is an error. |
| T-5 A crash on input nobody foresaw | `ToMathML` keeps its `recover`; the fuzz test finds them first. |
| T-6 Markup injection: TeX that writes `<`, `&` or `"` into the MathML | Every text and attribute value is escaped; the output is checked as XML by the tests and the fuzz test. |
| T-7 Colours and lengths taken from the input into attributes | Accepted only in their known forms (colour names, `#rrggbb`, numbers with a TeX unit); anything else is dropped. |

## 8. Tests

- The harness (section 6), with every formula of the corpus.
- `FuzzToMathML`: any input gives, without a panic and within the limits, either an error or XML that `mathml.Parse` reads.
- Unit tests for the tokenizer, the macro expansion and its limits, the environments and mhchem.
- Coverage of the package at 80% or more.

## 9. Order of work

1. Corpus, reference and harness, with treeblood still in place.
2. Tokenizer, groups, scripts, symbols (generated from public Unicode data), fractions, roots, fonts, spaces, text.
3. Large operators, functions, delimiters, accents, arrows.
4. Environments.
5. Macros.
6. mhchem.
7. Switch `ToMathML` to the new converter; the harness then compares with `reference.mml`; treeblood leaves `go.mod`; `NOTICE.md` and B-38 are updated; showcases are set and compared page by page with the last release.
8. Fuzz overnight; fix; done.

## 10. Done when

Every corpus formula is equal or an accepted difference; the showcases look the same (or better, for listed differences); the fuzz test ran 8 hours with no new finding; coverage is 80% or more; `go.mod` no longer names treeblood.
