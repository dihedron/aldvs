# aldvs: language extensions, `--strict` and `.adox`

- **Document version:** `0.3.0`
- **Status:** The framework is built (parser, `--strict`, `.adox`, `:aldvs-min-version:`, `--assume-version`, the ASG, `index::[]`); `lof`, `lot` and `pagebreak-odd` are built too (no links in the lists). It answers B-13 (which block macros matter) and gives B-24 (block content in footnotes) a place.
- **Module:** `github.com/dihedron/aldvs`

## 1. Why

AsciiDoc has four block macros that the parser reads: `image`, `video`, `audio` and `toc`. The PDF renderer sets all four, so there is no gap to close in the standard language (B-13). What a document tool wants beyond them, a list of figures, a list of tables, a placed index, a footnote with a table in it, is not AsciiDoc. aldvs may add it, as long as two things hold: an author can see that a document uses it, and an author can forbid it, so that the same file reads the same in every AsciiDoc processor.

An **extension** is syntax that another AsciiDoc processor would read differently (a block macro it does not know is a paragraph of text to it) or not at all.

## 2. What is, and is not, an extension

| It is | It is not |
| :--- | :--- |
| a block macro that is not `image`, `video`, `audio` or `toc` (section 5) | a document attribute that aldvs reads, such as `:eqnums:` or `:tex-macro-reals:`: other processors ignore an attribute they do not know, and the page still reads |
| a block style or a block form that AsciiDoc does not define (B-24's `[footnote]` open block, if it is built) | a renderer option (`-O name=value`) or a theme: they change how the page looks, not what the text means |
| | `stem`, `latexmath` and `asciimath`, which are AsciiDoc |

The rule for a new feature: if another processor would show different text, it is an extension and goes through this spec; if it would show the same text, it is an attribute or a theme and does not.

## 3. The rules

1. A file named **`.adoc`** MAY use extensions. They are allowed unless the run is `--strict`.
2. **`--strict`** is a boolean option of `document convert` and `document parse`. With it, a `.adoc` file that uses an extension is **refused** (fail closed): the conversion stops with the error `extension.forbidden` at the first use, which names the file, the line and the extension, and no output is written. It is not ignored and not set as text.
3. A file named **`.adox`** is expected to use extensions; the name says so. `--strict` does not apply to it. When `--strict` is given and a file is `.adox`, aldvs prints one warning, `--strict is ignored for book.adox: an .adox file is meant to use extensions`, and goes on. The warning is not an error and does not change the exit status.
4. The decision is made **per root file**, the file named on the command line. A file read with `include::` takes the status of the file that includes it: an `.adoc` that includes an `.adox` in a `--strict` run is refused at the first extension, as if the extension were written in it.
5. Without `--strict` an extension in a `.adoc` file is allowed and silent. aldvs does not warn about it: the author chose not to forbid it.
6. Standard input has no name and is treated as `.adoc`. There is no option to say it is `.adox`: without `--strict` the two behave the same, and with `--strict` the author asked for no extensions.
7. `.adox` is not an AsciiDoc file for other tools. Editors and forges that render `.adoc` will not render it; that is the price, and it is the reason the `.adoc` route exists.
8. The output name from `book.adox` is `book.pdf`, as from `book.adoc`.

Why per root file and not per file: one switch, one place to read it. A run is either allowed to use extensions or it is not; a mixed run would need a rule for every include, and an include is already a way to hide text.

## 4. How the parser tells

`macroRx` in `pkg/asciidoc/parser/blocks.go` is a closed list, `image|video|audio|toc`. It becomes a general shape, `^([a-z][a-z0-9-]*)::(\S*?)\[(.*)\]$`, and the name decides:

- a core name: read as today;
- a name in the registry of extensions (`pkg/asciidoc/ext`, a map from name to what it takes): read as `ast.Macro` with `Extension: true`; in a strict run, an error `extension.forbidden`;
- any other name: a paragraph, as in AsciiDoc and as today.

`parser.Options` gets `Strict bool`; the command line sets it from `--strict` and the file name. The check is in the parser, so that no renderer can be reached by an extension in a strict run. A renderer that does not know an extension reports `pdf.unsupported` (info) and sets nothing.

The syntax tree marks an extension node, so that `aldvs document parse` shows it. `document parse` takes `--strict` too, for both formats. Without it the ASG confirms the extension: it gives the macro as the node it gives `image` today, `{"name": "lof", "form": "macro", "target": "", ...}`, where now `pkg/asciidoc/asg` drops a macro it does not know with the note `asg.omitted`. With `--strict` the parse fails with `extension.forbidden`, as in a conversion.

## 5. The registry and the version

Each entry of the registry (`pkg/asciidoc/ext`) records the **version of aldvs in which the extension was added**, `Since: "0.4.0"`. The version is what an author needs to know to say what a document asks of its converter.

A document may declare **`:aldvs-min-version: 0.4.0`** in its header, in an `.adox` file or in an `.adoc` one. It is a plain attribute, so other processors ignore it. The rules:

1. When the declared version is higher than the version of the running aldvs, the conversion stops before the body is read, with the error `version.too-old`: `book.adox needs aldvs 0.4.0 or later; this is aldvs 0.3.0`. Without it an older aldvs would read `lof::[]` as a paragraph of text and the author would find out from the PDF.
2. The check does not depend on `--strict`: the attribute is not syntax and it is not an extension.
3. A value that is not a version (`x.y.z`, with an optional `v` and a pre-release suffix that is ignored) is the error `version.invalid`.
4. **The version the check compares against.** A release build is stamped with its version by the linker (`-X .../pkg/metadata.Version=`, which GoReleaser does); a build from a checkout is not, and `metadata.Version` stays `0.0.0`. On an unstamped build:
   - the hidden option **`--assume-version=0.4.2`**, or the environment variable **`ALDVS_ASSUME_VERSION`** (one setting, two ways to give it; the option wins), says which version to compare with, so that a developer can try a document that needs a version the checkout has not reached, and the older one it must refuse;
   - with neither, the check is skipped: a developer's build must be able to read what it is developing.

   On a **release build** (a stamped version) the setting is inhibited: the option is refused (`--assume-version is not available in a release build`, an error) and the variable is ignored with one warning (`ALDVS_ASSUME_VERSION is ignored in a release build`). A released aldvs cannot be told to pretend, because the check is a promise to the author that the document is read by a converter that knows it. The option is `hidden` in the help and the man page, and is not in the manual; it is described here and in the contributor notes. A value that is not a version is `version.invalid`. `aldvs --version` prints the real version, and adds `(assumed 0.4.2)` when the setting is used.
5. When the header declares a version and the body uses an extension whose `Since` is higher, the parser warns, `extension.min-version`: `lof needs aldvs 0.4.0; the document declares 0.3.0`. The author is told to raise the number. There is no warning when the attribute is absent: it is optional.
6. `aldvs document parse` and `convert` do the same check, and take the same hidden option.

## 6. The first extensions

Proposals, to be cut or added by the owner. All are block macros with an empty target and set up the PDF only:

| Macro | What it sets |
| :--- | :--- |
| `lof::[]` | a list of figures, with page numbers, where the macro stands |
| `lot::[]` | a list of tables |
| `index::[]` | the index, where the macro stands, in place of the `[index]` section style |
| `pagebreak-odd::[]` | a break to the next right-hand page |

Each has a theme key for its title and entries, and an entry in the manual's chapter on extensions. A name is not reserved by AsciiDoc: Asciidoctor treats an unknown block macro as text, so a document set by aldvs and by another processor differs only in these lines, which is what `--strict` exists to catch.

B-24 adds `[footnote#id]` as a block style (`Since: 0.5.0`): an open block that holds the blocks of a footnote, and `footnote:id[]` in the text refers to it; the first reference numbers it. aldvs sets it at the foot of the page; another processor shows it where it stands. `--strict` refuses it (`extension.forbidden`), a missing id is `footnote.id`, an unreferred block is `footnote.unused`. It does not split between pages. Each of the macros above gets its `Since` when it is built.

## 7. What changes

| Where | Change |
| :--- | :--- |
| `pkg/asciidoc/parser` | the general shape of `macroRx`; `Options.Strict`; the error `extension.forbidden` |
| `pkg/asciidoc/ext` (new) | the registry: name, target form, whether the target may be empty, `Since` |
| `pkg/asciidoc/ast` | `Macro.Extension bool` |
| `internal/command/document` | `--strict` on `convert` and `parse`; the file extension decides the mode per file; the warning of rule 3; the check of `:aldvs-min-version:`; the hidden `--assume-version`, bound to `ALDVS_ASSUME_VERSION` |
| `pkg/asciidoc/asg` | an extension macro is given as the `image` macro is, and not dropped |
| `pkg/metadata` | the version comparison (one function, `AtLeast(v string)`), and `Effective(assumed string)`: the version to compare with, the assumed one on an unstamped build, an error on a stamped one |
| `pkg/render/pdf` | the macros of section 5 |
| docs | the manual: a chapter on extensions and on `--strict`; README: one line; the known limitations section |

## 8. Tests

- a `.adoc` with `lof::[]`: converts without `--strict`, fails with it, names the line;
- the same text as `.adox`: converts with and without `--strict`, with the warning in the second case;
- an unknown name (`nothing::[]`) is a paragraph in both modes, as in AsciiDoc;
- an include of an `.adox` from a strict `.adoc`;
- `-` (standard input) with an extension: converts, and fails with `--strict`;
- the syntax tree shows the extension; the ASG confirms it without `--strict` and the parse fails with it;
- `:aldvs-min-version:` higher, equal and lower than the running version; invalid; an unstamped build with and without the assumed version (option, variable, both, the option winning); a stamped build with the option (error) and with the variable (warning, ignored); an extension newer than the declared version.

## 9. Not decided

- Whether an unknown macro name that a newer aldvs would read should be told apart from a paragraph (it cannot be: the older aldvs does not have the name; the version attribute is the answer).
- Whether `--strict` should also refuse the attributes of aldvs (`:tex-macro-*:`), which section 2 says it does not.
- Whether the registry may be extended by a file in the document's directory (a plug-in): no, not in this step; a language that every aldvs reads the same is the point.
