# aldvs: right to left documents

- **Document version:** `0.1.0`
- **Status:** Built (B-23), with the gaps of section 5.
- **Module:** `github.com/dihedron/aldvs`

## 1. Rule

A document is set right to left when its `lang` is one of ar, fa, he, iw, ur, ps, sd, ckb, yi, dv; the attribute `dir` (`rtl` or `ltr`) overrides the language. A block with its own `lang` takes the direction of that language, unless `dir` is set.

## 2. What turns round

The page builder keeps one rule: a position measured from the left edge is measured from the right edge. A block added at distance `d` with width `w` in a column of width `W` goes to `W-d-w` (`builder.add`), so indents, lists, the TOC, centred and edge-aligned blocks follow without a rule of their own. Beside it:

| Element | In a right to left document |
| :--- | :--- |
| paragraph | the direction is set on every text (`SettingDirection`); `left` and `right` alignment swap (`format`) |
| list | marker and indent on the right (by the rule above and the paragraph direction) |
| table | the columns are in the other order and the left lines, padding and alignment go to the right; the cells of a row are given in the reverse order, so a cell over several rows is mirrored with the rest |
| float | `float=left` and `float=right` mean the physical sides, as in AsciiDoc: the picture or table is at that edge and the text runs round it |
| admonition, quote, sidebar | the bar, the lines and the padding of the left side go to the right; the rounded bar is drawn mirrored |
| footnotes | the rule above them starts at the right edge; the number of a note of blocks is in the right margin |
| running head and foot | the left and right zones swap (a consequence of the paragraph direction and alignment) |
| code | left to right, always |
| formula | left to right: an inline formula is one box, not broken across lines |

## 3. What the document brings

- **A font.** The theme may name `fallback-font`; a paragraph's font stack is the font of the text, the fallback, the mono font (`builder.stackFor`). The label check (`pdf.glyph`) counts the fallback.
- **Labels.** The Arabic and Persian packs are not embedded (the embedded fonts cannot draw them, `aldvs-locales.md`); `--lang-dir` gives them. `testdata/example/lang/ar.yaml` is the example.

## 4. The showcase

`testdata/example/article-rtl.adoc`, set with the example theme (which names Noto Naskh Arabic as `fallback-font`) and `--lang-dir testdata/example/lang`, as `aldvs-showcase-article-rtl[-ua].pdf`.

## 5. Not done

- Digits are not turned into Arabic-Indic digits: the author writes the digits they want.
- The words of the running head and foot (`Page 1 of 3`) are the theme's own (`aldvs-locales.md`).
- Hebrew was not tried: the example theme has an Arabic font only.
