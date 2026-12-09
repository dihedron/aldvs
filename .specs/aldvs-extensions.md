# aldvs: language extensions, `--strict` and `.adox`

- **Document version:** `0.1.0`
- **Status:** Draft, for the owner's review. Nothing here is built. It answers B-13 (which block macros matter) and gives B-24 (block content in footnotes) a place.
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
6. Standard input has no name. Input read from `-` is treated as `.adoc`; `--adox` (a boolean, only for `-`) says it is `.adox`. Open: confirm the name of the option.
7. `.adox` is not an AsciiDoc file for other tools. Editors and forges that render `.adoc` will not render it; that is the price, and it is the reason the `.adoc` route exists.
8. The output name from `book.adox` is `book.pdf`, as from `book.adoc`.

Why per root file and not per file: one switch, one place to read it. A run is either allowed to use extensions or it is not; a mixed run would need a rule for every include, and an include is already a way to hide text.

## 4. How the parser tells

`macroRx` in `pkg/asciidoc/parser/blocks.go` is a closed list, `image|video|audio|toc`. It becomes a general shape, `^([a-z][a-z0-9-]*)::(\S*?)\[(.*)\]$`, and the name decides:

- a core name: read as today;
- a name in the registry of extensions (`pkg/asciidoc/ext`, a map from name to what it takes): read as `ast.Macro` with `Extension: true`; in a strict run, an error `extension.forbidden`;
- any other name: a paragraph, as in AsciiDoc and as today.

`parser.Options` gets `Strict bool`; the command line sets it from `--strict` and the file name. The check is in the parser, so that no renderer can be reached by an extension in a strict run. A renderer that does not know an extension reports `pdf.unsupported` (info) and sets nothing.

The syntax tree marks an extension node, so that `aldvs document parse` shows it. The ASG (the conformance output) has no node for it; `parse --format asg` of a document that uses one fails with the name of the extension. Open: confirm, or emit an `unknown` block.

## 5. The first extensions

Proposals, to be cut or added by the owner. All are block macros with an empty target and set up the PDF only:

| Macro | What it sets |
| :--- | :--- |
| `lof::[]` | a list of figures, with page numbers, where the macro stands |
| `lot::[]` | a list of tables |
| `index::[]` | the index, where the macro stands, in place of the `[index]` section style |
| `pagebreak-odd::[]` | a break to the next right-hand page |

Each has a theme key for its title and entries, and an entry in the manual's chapter on extensions. A name is not reserved by AsciiDoc: Asciidoctor treats an unknown block macro as text, so a document set by aldvs and by another processor differs only in these lines, which is what `--strict` exists to catch.

B-24 would add `[footnote]` as a block style. It is not part of this step.

## 6. What changes

| Where | Change |
| :--- | :--- |
| `pkg/asciidoc/parser` | the general shape of `macroRx`; `Options.Strict`; the error `extension.forbidden` |
| `pkg/asciidoc/ext` (new) | the registry: name, target form, whether the target may be empty |
| `pkg/asciidoc/ast` | `Macro.Extension bool` |
| `internal/command/document` | `--strict`, `--adox`; the file extension decides the mode per file; the warning of rule 3 |
| `pkg/render/pdf` | the macros of section 5 |
| docs | the manual: a chapter on extensions and on `--strict`; README: one line; the known limitations section |

## 7. Tests

- a `.adoc` with `lof::[]`: converts without `--strict`, fails with it, names the line;
- the same text as `.adox`: converts with and without `--strict`, with the warning in the second case;
- an unknown name (`nothing::[]`) is a paragraph in both modes, as in AsciiDoc;
- an include of an `.adox` from a strict `.adoc`;
- `-` with and without `--adox`;
- the syntax tree shows the extension; the ASG refuses it.

## 8. Not decided

- The ASG of a document that uses an extension (section 4).
- The name `--adox` for standard input.
- Whether `--strict` should also refuse the attributes of aldvs (`:tex-macro-*:`), which section 2 says it does not.
- Whether the registry may be extended by a file in the document's directory (a plug-in): no, not in this step; a language that every aldvs reads the same is the point.
