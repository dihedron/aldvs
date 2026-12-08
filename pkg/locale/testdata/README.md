# Test data of the locale package

`lang/` holds language files for scripts that the fonts embedded in galley
(Noto Serif, Sans and Sans Mono: Latin, Greek and Cyrillic) cannot draw. They
are not embedded in the program; the tests give them to `--lang-dir`, and draw
them with fonts of a theme pack. The values are those of Asciidoctor's locale
files (MIT licence), by the translators named in each `source`.

See .specs/galley-locales.md, "Tests with scripts the embedded fonts lack".
