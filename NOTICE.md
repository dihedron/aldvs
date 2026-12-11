# Notice

aldvs began from [boxes and glue](https://github.com/boxesandglue/boxesandglue), a PDF typesetting library in the spirit of TeX's algorithms, written by Patrick Gundlach (speedata), with contributions from Daniel Loader and others. Its line breaking, node model, tables, tagged PDF, PDF/A and PDF/UA support, and much more, are their work, and aldvs would not exist without it. Thank you.

aldvs is developed independently of it: it takes no upstream pull requests and keeps no API compatibility. The code that came from boxes and glue is being replaced or rewritten one file at a time; until a file is rewritten, its notices stay, and the upstream history is kept in the git log.

## Origins and licences

The `LICENSE` file says how aldvs's own work and these contributions are licensed. A copy of each contribution's licence is in `licenses/`; the files beside the code stay as they are.

| Part | Origin | Licence | Where |
| :--- | :--- | :--- | :--- |
| Typesetting library | [boxesandglue/boxesandglue](https://github.com/boxesandglue/boxesandglue), Copyright 2022 Patrick Gundlach, speedata | BSD 3-Clause | `licenses/boxesandglue-BSD-3-Clause.md` |
| PDF writer | [boxesandglue/baseline-pdf](https://github.com/boxesandglue/baseline-pdf) v1.1.37, same author; its PNG decoder is adapted from [gopdf](https://github.com/signintech/gopdf) (MIT) | Modified BSD | `pkg/pdf/License.md`, `pkg/pdf/pngdec.go` |
| SVG reader | [boxesandglue/svgreader](https://github.com/boxesandglue/svgreader) v0.0.10, same author | Modified BSD | `pkg/svgreader/License.md` |
| Bidirectional text | Adapted from the Go project's `golang.org/x/text/unicode/bidi`, Copyright 2009 The Go Authors | BSD-3-Clause | `pkg/text/bidi/LICENSE` |
| Hyphenation engine | Copied from [speedata/hyphenation](https://github.com/speedata/hyphenation) v1.0.5 (Patrick Gundlach), then changed to match single-letter patterns | CC0 | `pkg/text/hyphenation/LICENCE.md` |
| Text shaping | [boxesandglue/textshape](https://github.com/boxesandglue/textshape) v0.0.23, Copyright 2026 Patrick Gundlach; a Go port of [HarfBuzz](https://github.com/harfbuzz/harfbuzz) (see `pkg/text/textshape/README.md`). The command line programs were left out | MIT | `pkg/text/textshape/LICENSE` |
| PDF import | [boxesandglue/gofpdi](https://github.com/boxesandglue/gofpdi) v1.0.26, Copyright 2019-2020 David Barnes | MIT | `internal/gofpdi/LICENSE` |
| PDF reader | [speedata/pdfdisassembler](https://github.com/speedata/pdfdisassembler) v0.0.9, Copyright 2026 Patrick Gundlach. The command line programs and examples were left out | MIT | `internal/pdfdisassembler/LICENSE` |
| Math font of the PDF renderer | [Latin Modern Math](https://ctan.org/pkg/lm-math), by B. Jackowski, J. M. Nowacki, P. Strzelczyk (GUST e-foundry); `latinmodern-math.otf` of lm-math, unmodified, embedded in the program | GUST Font License | `licenses/GUST-Font-License.txt`, `pkg/typeset/frontend/math/mathfont/GUST-FONT-LICENSE.txt` |
| Fonts of the PDF renderer | [Noto Serif, Noto Sans and Noto Sans Mono](https://github.com/notofonts), Copyright 2022 The Noto Project Authors; 10 files, unchanged, embedded in the program | SIL Open Font License 1.1 | `licenses/Noto-OFL-1.1.txt`, `pkg/theme/builtin/default/fonts/OFL.txt` |
| Icon fonts of the PDF renderer | [Font Awesome Free](https://fontawesome.com) 6.7.2, Copyright Fonticons, Inc.; Solid, Regular and Brands, 3 files, unchanged, embedded in the program, with the table of icon names made from its metadata (`pkg/theme/builtin/default/fonts/icons_data.go`). The icons are CC BY 4.0, the fonts SIL OFL 1.1, the code MIT | CC BY 4.0, SIL OFL 1.1, MIT | `licenses/FontAwesome-Free-6.txt`, `pkg/theme/builtin/default/fonts/FontAwesome-LICENSE.txt` |
| Font of the manual (not part of the program) | [Cardo](https://github.com/google/fonts/tree/5f99a56415a5d804aa991b1ffe621f7d9b1dc90b/ofl/cardo) Regular, Bold and Italic, Copyright 2002-2011 David J. Perry; 3 files, unchanged, in the theme of `docs/manual/theme`, embedded as subsets in the manual PDF | SIL Open Font License 1.1 | `docs/manual/theme/fonts/OFL-Cardo.txt` |
| Chinese font of the tests (test data only) | A subset of [Noto Sans CJK SC](https://github.com/notofonts/noto-cjk), Copyright 2014-2021 Adobe, made with `tools/subsetfont`; a Modified Version that does not use the Reserved Font Name | SIL Open Font License 1.1 | `pkg/locale/testdata/fonts/OFL.txt` |
| Language packs (labels such as Note, Figure, Table of Contents) | Taken from the locale files of [Asciidoctor](https://github.com/asciidoctor/asciidoctor) (`data/locale`), by the translators named in the `source` of each file in `pkg/locale/builtin`; the Italian warning differs, see `pkg/locale/gen/overrides.yaml` | MIT | `pkg/locale/builtin/` |
| Hyphenation patterns | TeX [hyph-utf8](https://github.com/hyphenation/tex-hyphen) collection, 46 sets, unchanged; authors and licences differ by language. Ten sets with permissive licences (en, en-gb, en-us, de, fr, es, it, pt, nl, pl) are embedded in the PDF renderer through the package `patterns`; the other sets are data files that a program may load itself | per language | `patterns/LICENSE-<tag>.md`, `patterns/README.md` |

## Dependencies kept outside the repository

General-purpose libraries that other projects use as they are: `github.com/andybalholm/brotli` (MIT) and `github.com/clipperhouse/uax29` (MIT), `github.com/alecthomas/chroma/v2` (MIT, source highlighting) with `github.com/dlclark/regexp2/v2` (MIT), `go.yaml.in/yaml/v3` (MIT and Apache-2.0, themes), `github.com/f1sherb0y/mermaid-go` (MIT, Mermaid diagrams; a Go port of mermaid, dagre, fcose, d3 and khroma, which are MIT, ISC and BSD-licensed, with a patched copy of go-text/typesetting, see its NOTICE.md) with `golang.org/x/image` (BSD-3-Clause) and the ELK layout `github.com/d2lang/elk-go` (EPL-2.0, with Apache-2.0 and BSD parts; used unmodified, its source is at that address), and, for the command line, `github.com/jessevdk/go-flags` (BSD-3-Clause) and `golang.org/x/sys` (BSD-3-Clause). The Go module cache holds each licence file.
