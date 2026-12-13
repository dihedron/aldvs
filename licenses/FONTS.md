# Fonts

The PDF renderer embeds Noto Serif/Sans/Mono (`pkg/theme/builtin/default/fonts/`), Latin Modern Math (`pkg/typeset/frontend/math/mathfont/`), and Font Awesome Free (`pkg/theme/builtin/default/fonts/`); see `NOTICE.md` for their licences. The fonts listed below are test fixtures and are not embedded in the compiled binary.

| Font | Copyright | Licence | Where |
| :--- | :--- | :--- | :--- |
| Noto Sans, Noto Serif, Noto Sans Arabic, Noto Naskh Arabic, Noto Sans Hebrew, Noto Serif Hebrew, Noto Sans Devanagari, Noto Sans Thai | Copyright 2015 Google LLC (Noto Project) | SIL Open Font License 1.1 (`SIL-OFL-1.1.txt`) | `testdata/fonts/`, and Noto Naskh Arabic in `testdata/example/theme/fonts/` |
| `NotoSansLatinCFF2048-Regular.otf`, a subset of Noto Sans converted to CFF outlines at 2048 units per em | Copyright 2015 Google LLC; conversion by aldvs | SIL Open Font License 1.1 | `testdata/fonts/` |
| Crimson Pro | Copyright 2018 The Crimson Pro Project Authors (https://github.com/Fonthausen/CrimsonPro) | SIL Open Font License 1.1 | `testdata/fonts/` |
| TeX Gyre Heros | Copyright 2006, 2009 B. Jackowski and J. M. Nowacki (GUST) | GUST Font License (`GUST-Font-License.txt`) | `testdata/fonts/` |
| Latin Modern Math | B. Jackowski, J. M. Nowacki, P. Strzelczyk (GUST) | GUST Font License | `pkg/typeset/frontend/math/testdata/` |
| Roboto (`Roboto-Regular.{ttf,woff2}`, `Roboto-Variable.ttf`) | Copyright Google LLC (Roboto Project) | Apache-2.0 (`Apache-2.0.txt`) | `pkg/text/textshape/testdata/fonts/`, `pkg/text/textshape/ot/testdata/` |
| HarfBuzz and textshape test corpus fonts (test data only, not shipped in releases) | Upstream HarfBuzz shaping test suite (`harfbuzz/test/shape/data`) and `boxesandglue/textshape` fixtures (SIL OFL 1.1, Apache-2.0, MIT/CC-BY for Twemoji/chromacheck subsets; see `pkg/text/textshape/testdata/COPYING` and upstream HarfBuzz test suite) | per font | `pkg/text/textshape/testdata/`, `pkg/text/textshape/ot/testdata/`, `pkg/text/textshape/harfbuzz-tests/fonts/` |
