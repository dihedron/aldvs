# Locales: language packs for the labels galley adds

Status: accepted. Implemented: step 1 (package `pkg/locale`), step 2 (labels from the request, `text-transform`, the `pdf.glyph` warning) and step 3 (`--lang`, `--lang-dir`, the `lang` commands). Unsetting a caption attribute (`:figure-caption!:`) is not done: the parser drops an unset attribute and the renderer cannot tell it from one never set. Backlog: B-22.

## Goals

- The words galley puts in a document that its author did not write (the label of an admonition, "Figure 3.", "Table of Contents") come from a language pack, not from the code.
- galley ships packs inside the program for every language that Asciidoctor has a translation of and that the embedded fonts can draw (see "The packs that ship").
- A person may add or override a language with a directory of plain YAML files.
- The language is chosen on the command line, or by the document's own `lang`.

## Which labels

Today the words are in the code: `NOTE` and its kin in `boxes.go`, "Figure", "Table" and "Example" in front of a numbered title, "Appendix A:" in `numbering.go`, and "Table of Contents" in `toc.go`. They move to the pack. The set is the labels that Asciidoctor translates with its locale files (`data/locale/attributes-*.adoc`), so that a document written for Asciidoctor means the same thing here, and the same attribute names keep working:

| key in the pack | Asciidoctor attribute | English |
|---|---|---|
| `admonition.note` | `note-caption` | Note |
| `admonition.tip` | `tip-caption` | Tip |
| `admonition.important` | `important-caption` | Important |
| `admonition.warning` | `warning-caption` | Warning |
| `admonition.caution` | `caution-caption` | Caution |
| `caption.figure` | `figure-caption` | Figure |
| `caption.table` | `table-caption` | Table |
| `caption.example` | `example-caption` | Example |
| `caption.listing` | `listing-caption` | Listing |
| `caption.appendix` | `appendix-caption` | Appendix |
| `signifier.chapter` | `chapter-signifier` | Chapter |
| `signifier.part` | `part-signifier` | Part |
| `reference.section` | `section-refsig` | Section |
| `title.toc` | `toc-title` | Table of Contents |
| `title.preface` | `preface-title` | Preface |
| `label.untitled` | `untitled-label` | Untitled |
| `label.version` | `version-label` | Version |
| `label.last-update` | `last-update-label` | Last updated |

`caption.listing` and `title.preface` are not set in Asciidoctor unless the document sets them: a listing has no caption label, and a preface has no title, by default. In a pack they are used only when the document asks for them (a captioned listing, a preface titled by the label); the English values are there so that a language can translate them.

## The file

A language file is plain YAML named after the language: `it.yaml`, `pt-BR.yaml`.

```yaml
lang: it
name: Italiano
source: Asciidoctor, data/locale/attributes-it.adoc, by Marco Ciampa; caution revised
admonition:
  note: Nota
  tip: Suggerimento
  important: Importante
  warning: Avvertenza
  caution: Attenzione
caption:
  figure: Figura
  table: Tabella
  example: Esempio
  appendix: Appendice
signifier:
  chapter: Capitolo
  part: Parte
title:
  toc: Indice
label:
  untitled: Senza titolo
  version: Versione
  last-update: Ultimo aggiornamento
```

- `lang` is required and must be the file name without `.yaml`. It is a language tag (BCP 47): a language in lower case, and a region in upper case after a `-` (`pt-BR`). `pt_BR` is read as `pt-BR`.
- `name`, `source` and `aliases` (a list of other tags the file answers to) are optional.
- Every other key is a label of the table above. A key the file leaves out is not an error: it is taken from the language the tag falls back to (below). A key that is not in the table is an error that names it and the line.
- A value is plain text on one line, without markup. An empty value is an error: a document that does not want a label unsets the attribute (below).
- `galley lang check FILE...` reads files as `theme check` reads themes: unknown keys, a name that is not the tag, empty values, and a value with a newline are errors; a key that is missing is a warning that says which language the label will come from.

## Choosing the language

The language of the labels is, in order:

1. `--lang=LANG` on the command line;
2. the document's `:lang:` attribute;
3. `en`.

`--lang` changes the labels only. The language that hyphenation and the language of the document in the PDF follow stays the document's own `:lang:` (and `[lang=de]` on a block), so that an English document can be given Italian labels for a test without being hyphenated as Italian.

`--lang-dir=DIR` names a directory of language files. It defaults to none. A file there answers for its tag before the embedded one, and a tag the program does not know can be added the same way. The directory is a command line argument, like the theme directory: a document cannot name one.

### Falling back

A label is looked for in this order, and the first that has it wins:

1. the document: an attribute of the table (`:note-caption: Nota`, `:figure-caption: Fig.`), as Asciidoctor has it. A document attribute always wins; an attribute that is unset (`:figure-caption!:`) removes the label, and with it the number of a figure, as in Asciidoctor;
2. the file for the full tag (`pt-BR`) in `--lang-dir`, then the embedded one;
3. the file for the language alone (`pt`), in `--lang-dir`, then the embedded one;
4. `en`, which is always embedded and has every key.

A tag that has no file at all (`--lang=sv`) is not an error when the document gave it: the labels are English, and one warning says that no language pack `sv` was found and where galley looked. `--lang=sv` on the command line, with no such file, is an error: the person asked for it by name.

## The packs that ship

The embedded packs are the languages of Asciidoctor's locale files (MIT licence, translators credited in each file and in `NOTICE.md`), which speakers of those languages wrote and keep, with these differences:

- Only the languages that the embedded fonts can draw ship. Noto Serif, Sans and Sans Mono hold Latin, Greek and Cyrillic; a pack that cannot be shown is no help. Left out: Arabic (`ar`), Persian (`fa`), Japanese (`ja`), Korean (`ko`), Thai (`th`), and Chinese (`zh-CN`, `zh-TW`). A person who has a font for one of them adds the pack with `--lang-dir` and names the font in a theme (see "Tests with scripts the embedded fonts lack").
- Italian differs from Asciidoctor in one label, by the owner of galley, a native speaker: the warning is `Avvertenza`, the caution stays `Attenzione`. Asciidoctor has `Attenzione` for both, which makes the two kinds of box look alike. The difference is listed in `pkg/locale/gen/overrides.yaml`, which the test that compares the packs with their source reads, and it is offered back to Asciidoctor.

The tags, as Asciidoctor names its files, written as BCP 47: `be`, `bg`, `ca`, `cs`, `da`, `de`, `en`, `es`, `fi`, `fr`, `hu`, `id`, `it`, `nb`, `nl`, `nn`, `pl`, `pt`, `pt-BR`, `ro`, `ru`, `sl`, `sr`, `sr-Latn`, `sv`, `sw`, `tr`, `uk`, `vi`. A language that does not have every key (Asciidoctor's files are not all complete) takes the missing ones from English.

A test keeps the promise: for every embedded pack, every label is looked up in the embedded font of the text and of the heading, and each character must have a glyph there. A pack that fails is not embedded. It matters most for Vietnamese (`vi`), whose letters stack several marks, and for the Cyrillic packs (`be`, `bg`, `ru`, `sr`, `uk`).

The renderer also warns once, `pdf.glyph`, for each label that the font it is set in has no glyph for, and names the key. This covers a pack from `--lang-dir` and the words of a document alike.

The format of a caption (`Figure 3.`) is the English one in every pack for now; a language that needs another format gets a key for it when a speaker asks. Asciidoctor has no chapter or part word for some languages; those keys are missing from the file, and the English word is used until someone adds them.

## Tests with scripts the embedded fonts lack

The language files `pkg/locale/testdata/lang/zh-CN.yaml` and `ar.yaml` are in place (the values are Asciidoctor's). The tests run them through `--lang-dir`, with a theme pack whose fonts can draw them; they are skipped, with a message that says which font is missing, when a font fixture is not there.

- **Fonts.** Arabic and Hebrew: `testdata/fonts/NotoSansArabic-Regular.ttf`, `NotoNaskhArabic-Regular.ttf` and `NotoSansHebrew-Regular.ttf` are in the repository. Chinese: no such font is in the repository, and a full CJK font is many megabytes. `tools/subsetfont` makes a subset with galley's own subsetter (`pkg/text/textshape/subset`) of the characters of `zh-CN.yaml` and a few more, from a Noto Sans CJK file the person gives it; the subset (`pkg/locale/testdata/fonts/NotoSansCJKsc-Subset.otf`, 35 KB, OFL) is committed with its licence. The tests are in `internal/command/document/scripts_test.go` and `internal/command/lang/lang_test.go`; they skip when a font fixture is missing.
- **A theme pack in the test**, made in a temporary directory: a manifest that names the font (`fonts:`), sets it as `pdf.text.font`, `pdf.block.heading.font` and the font of the admonition label, packed as a zip with `galley theme pack`, and found with `--theme-dir`. The tests of the theme loader and of the language loader share it.
- **What the tests check.**
  1. Chinese: `--lang=zh-CN --lang-dir=... --theme zh@1.0.0` gives a PDF whose text, read back, holds `注意` for a caution and `目录` for the table of contents, and no `pdf.glyph` warning.
  2. The same document without the theme gives the `pdf.glyph` warning for each label, once, with the key (`admonition.caution`), and a PDF anyway.
  3. Arabic: the labels are set right to left, in the order a reader reads them; the warning is absent with the Arabic font, present without.
  4. Bidi: a label that mixes scripts, written for the test (`ملاحظة (Note) 12`), keeps the Latin word and the number in order inside the Arabic; and an English admonition body inside an Arabic label's box is not reversed.
  5. A document whose own text is Chinese or Arabic, with English labels, draws with the same theme: the font of the theme is used for the body and the labels.
  6. `lang check` accepts the files, and rejects a copy with a key that is not in the table, an empty value and a name that is not the tag.
  7. Fallback: `--lang=zh` with no `zh` file and a `zh-CN` file with `aliases: [zh]` finds it; without the alias it is an error on the command line.
- The tests that read the PDF back use `pdftotext` and skip when it is not installed, as the other PDF tests do; the checks that need no PDF reader (the warning, the loader, the checker) come first so that a skip does not hide them.

## In the PDF

- A label is set with the style of its element; the pack holds the words, the theme holds the look. The admonition label is shown in capitals today, by the code. That moves to the theme as `pdf.block.admonition.label.text-transform: uppercase` (also `none`, `lowercase`), so that a pack does not have to shout and a language that has no capitals is not affected. The default theme says `uppercase`, so the English output does not change.
- The numbered title of a figure, table or example is `LABEL N. ` as now; `LABEL` comes from the pack.
- The table of contents title comes from `title.toc` unless the document sets `:toc-title:`, as now.
- The text a theme puts in the header and the footer (`{doctitle}`, "Page {page-number} of {page-count}") is the theme's own: it is not translated by a pack. A theme in another language writes its own words.

## Code

- Package `pkg/locale`, with no dependency on a renderer: `Load(tag string, dirs ...fs.FS) (*Pack, error)`, `(*Pack).Label(key string) string`, the fallback chain, the table of keys with the attribute names, and a reader for a directory of files. The embedded packs live in `pkg/locale/builtin/` (one YAML file each, made by `pkg/locale/gen`), as the default theme lives in `pkg/theme/builtin/`.
- The request to a renderer carries the labels as data: a map of key to text, already resolved for the document, document attributes included. A renderer does not look files up.
- Commands: `--lang` and `--lang-dir` on `document convert`; `galley lang list` (the languages found, embedded or in the directory), `galley lang dump LANG` (the effective labels of a language, one per line with where each came from), `galley lang check FILE...`.

## Order of work

1. `pkg/locale`: the table of keys, the file reader and checker, the embedded packs, the fallback chain; tests first. The embedded files are generated from Asciidoctor's, by `pkg/locale/gen`, and a test compares each embedded value to the source file, except the values listed in `pkg/locale/gen/overrides.yaml`.
2. The PDF renderer takes its labels from the request; `text-transform` in the theme; the `pdf.glyph` warning.
3. `--lang`, `--lang-dir` and the `lang` commands.
