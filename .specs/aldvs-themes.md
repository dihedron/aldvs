# Themes: named fonts and colours, inheritance, packs, inline overrides

Status: accepted. Implemented: the pack loader (`pkg/theme`), the PDF renderer on the new layout, `--theme NAME[@VERSION]` and `--theme-dir` (the packs travel in the request as data; pictures of the theme come from `images/`), and `theme init|pack|unpack|check|show` (check in depth; show with the source of each value). The roles of inline text (`pdf.roles.NAME`: colour, background, font, bold, italic, underline, overline, line-through) are implemented, with the built-in Font Awesome 6 icon fonts (`default-icon-font`, `default-icon-regular-font`, `default-icon-brands-font`); roles on blocks and the overrides of a block by named attribute (tables, listings, admonitions, examples, sidebars, quotes, images, and the text of any block) are implemented; the overrides of inline macros other than icons are not.

## Goals

- Every element that has text can use its own font and colour.
- aldvs embeds three fonts (sans, serif, mono) and an icon font. A theme names them, and fonts of its own, by key.
- A theme has a name and a description, and may extend another theme by name. What it does not set it takes from its parent. A theme that extends nothing extends `default`, which sets every style item.
- A theme ships as a pack: a zip archive. A pack may also be a directory with the same layout while it is being written.
- An element in the document may override the theme for itself, with attributes that are valid AsciiDoc.

## Manifest

The manifest is `theme.yaml`. At the top level:

| key | meaning |
|---|---|
| `name` | the name other themes use in `extends`; required. Lower case letters, digits and `-`, starting with a letter |
| `version` | a semantic version (`1.0.3`, `2.0.0-rc.1`); optional, `0.0.0` when absent |
| `description` | one line |
| `author` | who wrote the theme, as `Name <email>`; optional |
| `maintainer` | who looks after it now, as `Name <email>`; optional |
| `extends` | the parent theme: `NAME` or `NAME@VERSION` (`enterprise@1.0.3`); `default` when absent |
| `fonts` | named fonts: key to file in `fonts/` |
| `colours` | named colours: key to `"#rrggbb"` or to another colour key |
| `pdf`, `docx`, `html` | the style of one renderer: the **name of a file of the pack** (`pdf: pdf.yaml`, `docx: style.dotx`, `html: style.css`), or for `pdf` and `docx` the settings inline as a mapping. See below |


**The look is written once.** The colours, fonts and text sizes that more than one output shares are read from `theme.yaml` and the `pdf` section, and the other outputs take what a theme sets differently from the default theme (`theme.Look`, `Look.Since`): headings, code, sidebar, quote bar, caption, table and admonition colours; the text, heading and code fonts; the text size, leading, title and heading sizes; page size and an even margin. Two colours of `colours:` serve the outputs the PDF does not colour: `default-link-colour` (HTML and Word) and `default-muted-colour` (HTML). A font of `fonts:` may carry `family: Georgia`, the CSS name HTML uses (the page does not carry font files). The `docx` section and the CSS file of `html:` come after and win: they are for what the shared look cannot say (Word header and footer text, a border radius). A theme that changes nothing of the shared look leaves each renderer's own defaults as they are.
### One style file for each renderer

Each renderer is styled in the technology of its own format, and the manifest only names the file:

| key | file | what it is |
|---|---|---|
| `pdf` | `.yaml` | the settings of the PDF renderer (the tree of the next section, without the `pdf:` line) |
| `docx` | `.dotx`, or `.yaml` | a Word template, whose styles, numbering, theme and page setup the output takes; or, until the template is read, the `docx:` keys of the manual |
| `html` | `.css` | a stylesheet that is added to the page |

The file is at the root of the pack, a plain name (not under `fonts/` or `images/`). A `yaml` file is read as if it were written inline under the key, so inheritance (below) is the same either way. A stylesheet cannot be merged by key: the stylesheets of the chain are put together, the parent's first, so that a later rule wins as in the cascade. A template cannot be merged either: the last one of the chain is used. `theme check` opens each file (the yaml parses, the CSS balances and cannot close the `<style>` element of the page, the template is a Word package with `styles.xml`), `theme pack` and `unpack` carry them, and `theme show` lists the files that are not yaml. A bare theme file (not a pack) has no files: its settings are inline.

Colours and fonts stay in `theme.yaml`, named once, for the yaml styles of every renderer.

`color` is accepted wherever `colour` is, in keys and in section names. Giving both for the same item is an error.

`author` and `maintainer` are one person each, in the form of an e-mail address with a display name (RFC 5322, as `net/mail` reads it); `Andrea Funtò <dihedron.dev@gmail.com>` is valid, a bare name is not. `version` follows semver 2.0.0.

```yaml
name: enterprise
version: 1.0.3
description: Company reports.
author: Andrea Funtò <dihedron.dev@gmail.com>
maintainer: Andrea Funtò <dihedron.dev@gmail.com>
extends: default
```

### The pack file

A pack in the theme directory is a zip archive named after its manifest: `NAME-VERSION.zip`. A manifest with no `version` has version `0.0.0`, so there are no unversioned packs. The manifest `theme.yaml` is at the root of the archive, next to `fonts/` and `images/`. The name of the file must be exactly that; the loader does not guess a name from the file, it reads the manifest and compares.

- `enterprise-1.0.3.zip` must hold `name: enterprise` and `version: 1.0.3`.
- `enterprise-0.0.0.zip` must hold `name: enterprise` and either `version: 0.0.0` or no `version`.

Several versions of one theme may be in the directory at once, each in its own file. A theme is identified by its name and version together.

A mismatch is an error that shows both: `enterprise-1.0.3.zip: the manifest says enterprise-1.0.4.zip`.

### Fonts

A font is a file in the pack's `fonts/` directory. The short form names one file (regular only); the long form names up to four:

```yaml
fonts:
  default-mono-font: JetBrainsMono-Regular.ttf
  corporate-sans:
    regular: Lato-Regular.ttf
    bold: Lato-Bold.ttf
    italic: Lato-Italic.ttf
    bold-italic: Lato-BoldItalic.ttf
```

A style that is not given is taken from the font the key replaces, or, for a new key, from the regular file, with a warning. A key in a child theme replaces the parent's entry of the same key as a whole.

The default theme defines `default-sans-font`, `default-serif-font`, `default-mono-font` and `default-icon-font`, and the colours `default-background-colour` and `default-text-colour`, besides the colours its other elements use.

### Missing fonts and images

A font file that is not in the pack does not stop the build. aldvs prints a warning that names the theme, the key and the file, and the element uses the font it would have inherited. `aldvs theme check` turns every such warning, and every missing image, into an error.

## The `pdf` tree and inheritance

Inheritance goes by containment. An element looks up a value in itself, then in the element that contains it, up to `pdf.text`; then in the parent theme, and last in `default`.

```
pdf.text                         root: font, size, leading, colour, align
  pdf.block                      what blocks share: padding, space-after, radius, border-*, background
    pdf.block.heading
    pdf.block.code
    pdf.block.admonition
      pdf.block.admonition.label
    pdf.block.example, sidebar, quote
    pdf.block.table
      pdf.block.table.header
    pdf.block.image
      pdf.block.image.caption
  pdf.footnote, pdf.header, pdf.footer (zones left, center, right), pdf.title-page, pdf.page
```

Font keys are looked up in `fonts`, colour names in `colours`. A colour that is not a name must be a literal `#rrggbb`. An unknown key is an error that names the key, the element and the file.

### Resolving `extends`

The loader looks for the parent by `name` in this order: the zip archives in the theme directory, by the `name` in their manifest, then the themes built into aldvs. The same rules pick the theme the user asks for (see "Selecting a theme"). Resolution rules:

- Parents are loaded first and merged down, so the child wins, key by key.
- A cycle (`a` extends `b` extends `a`, or a theme that extends itself) is an error that prints the chain: `theme cycle: a@1.0.0 -> b@1.0.0 -> a@1.0.0`.
- A parent that is not found is an error that names the child and the missing name.
- Two packs with the same name and version are an error (`enterprise-1.0.3.zip` and a copy of it named otherwise), and so is a pack that has the name of a built-in theme. Different versions of one name may be there together.
- `extends: NAME@VERSION` names that exact version; it must be there, or the error names the versions that are (`enterprise@1.0.2 not found; found 1.0.3, 1.1.0`). The version is exact: no ranges and no prefixes.
- `extends: NAME` takes the highest version by semver precedence among the releases (versions without a pre-release part); a pre-release is used only when asked for by its exact version. The built-in `default` has version `0.0.0`.
- A cycle is judged on name and version: `a@1` extends `a@2` extends `a@1` is a cycle; `a@2` extends `a@1` is not.
- The loader reads the manifest of each archive in the directory, not only the file names, so a wrongly named file is found.
- The chain is limited to 16 themes.
- Each pack's `fonts/` and `images/` are resolved against that pack, so a child may use a font file of its parent by key.

## Selecting a theme

The theme is chosen on the command line, never by the document:

- `--theme NAME@VERSION` names the theme, or `--theme NAME` for the highest release. It takes no path: a name, and nothing else, is looked up.
- `--theme-dir DIR` is the directory where the packs are looked for; it defaults to the current directory. It may also be the HTTP(S) address of a `themes.json` repository: see `aldvs-remote-themes.md`. Only the zip archives in it count (see "The pack file"); a pack that is still a directory is made into a zip with `aldvs theme pack` first. The built-in theme `default` needs no directory.
- With no `--theme`, the theme is `default`.

The document cannot name a theme or a theme directory, with an attribute in its header or any other way. Reasons: a document that chooses files on the machine that converts it is what the safe modes exist to stop, and the same document must give the same output wherever it is converted, with the theme the person who converts it picked. AsciiDoc itself defines no such attribute; Asciidoctor PDF has `pdf-theme` and `pdf-themesdir` (and `pdf-fontsdir`) for it, which aldvs does not copy. A document that sets them is not an error: they are ordinary attributes and aldvs ignores them.

## Overrides in the document

A block, and an inline image or similar macro, may override theme values with named attributes. A named attribute is the path of the theme key below the element, with the dots written as hyphens: `border-colour`, `border-width`, `font`, `colour`, `background`, `radius`, `padding`.

```asciidoc
[%header,cols="1,2",border-colour=black,border-width=3pt,header-font=corporate-sans]
|===
...
|===
```

Why hyphens and not `border.colour` or a `style:` list:

- The attribute list of AsciiDoc allows only letters, digits, `_` and `-` in a name (Asciidoctor's `NameRx` is `\w[\w-]*`). `border.colour=black` is not a named attribute there, and aldvs's parser takes a `.` in a name as a role (the shorthand `style#id.role%option`).
- `style` is the name of the first positional entry of the list, the block style (`[quote]`, `[NOTE]`). A named `style=` would set the block style, so it cannot hold overrides.
- Hyphenated names are valid in Asciidoctor, ignored by it, and survive in the ASG as plain attributes. A document with overrides still converts with other tools.

A value that holds a comma or a space is quoted. A value is a length with unit, a colour name or `#rrggbb`, or a font key, as in the theme. A bad value is a warning that names the attribute and the line, and the theme value is kept.

Existing attributes keep their names: `align`, `float`, `width`, `stripes`. Attributes of an element inside a block (the header row of a table, the caption of an image, the label of an admonition) carry the inner element's name as a prefix: `header-background`, `caption-align`, `label-colour`.

Precedence, last wins: theme, then `pdf.roles.<role>` for each role of the block in order (a role is a name in the theme with the same keys as an element), then attributes of the block.

## Commands

All take `--theme-dir` and `-b pdf`.

| command | job |
|---|---|
| `aldvs theme init DIR [--extends NAME] [--name NAME]` | write a pack skeleton: `theme.yaml` with `name`, `extends`, empty `fonts`, `colours` and `pdf`, and empty `fonts/` and `images/` |
| `aldvs theme pack DIR [-o FILE.zip]` | zip a pack, `theme.yaml` at the root of the archive; the file is named after the manifest (`NAME-VERSION.zip`) unless `-o` says otherwise, and `-o` with another name is refused when the target is the theme directory |
| `aldvs theme unpack FILE.zip [-o DIR]` | extract a pack; a path that leaves DIR, an absolute path or a link in the archive is an error |
| `aldvs theme check [THEME...]` | with no argument, check the theme directory; otherwise the named themes. See below |
| `aldvs theme show THEME` | print the effective theme as YAML with each value commented by its source |
| `aldvs theme dump` | as today: the default theme, the file to copy |

`check` is not shallow: it opens the archive and loads what the theme names. It takes `NAME[@VERSION]`, and with no argument checks every zip in the theme directory. It fails on any of these, and reports all it finds, not only the first:

- the manifest is not valid YAML, has an unknown key, or has a bad `name`, `version`, `author` or `maintainer`;
- the file name of a zip is not the name the manifest gives (see "The pack file");
- two packs have the same name and version;
- `extends` has a cycle or names a theme that is not found;
- the archive holds a path that leaves it, an absolute path, a link, a repeated name, or more than one `theme.yaml`;
- a key names a font or colour that is not defined;
- for every font of the theme, every file it names (regular, bold, italic, bold-italic) is in the archive under `fonts/`, with that name, and loads as a font: the file is read by the same loader the renderer uses, which must find a usable table of glyphs, metrics and character map, and the regular file must hold the basic Latin letters. A file that is there but is not a font (a renamed image, a truncated file) is an error that says what the loader said;
- for every image the effective theme names (`rule.image` of the header and the footer, and each `image:` macro in a zone text), the file is in the archive under `images/` with that name and loads as a picture: PNG and JPEG are decoded to the end, SVG is parsed and drawn by the same code as the renderer. A name that leaves `images/` is an error;
- for the themes it extends, the same checks, so that a broken parent is found where it is used.

It warns, and does not fail, on a file in `fonts/` or `images/` that nothing names, and on a font style that has no file (the regular file is used for it).

`show` prints one value per line, coloured when the output is a terminal:

```yaml
default-text-colour: dark-grey   # example; overrides black from default
default-serif-font: default-serif-font   # default
```

A value that the chosen theme sets and that replaces a parent's value says so, with the name of the theme the old value came from. A value that is inherited says which theme it comes from. `--no-colour` turns the colour off; the comments stay.

## Building the sample

`testdata/example/theme/theme.yaml` is the manifest of a pack. The sample build packs the directory `testdata/example/theme` (the manifest and the pictures of the theme, apart from the images of the document) into a theme directory under `dist/` with `aldvs theme pack`, and converts the sample with `--theme-dir dist/themes --theme example@1.0.0`.

## Migration

The current root sections (`page`, `base`, `heading`, `code`, `block`, and so on) move under `pdf:` as shown above. A theme file in the old layout gets an error that says so and names the new place of the first key it finds; there is no silent translation. `testdata/example/theme/theme.yaml` is in the new layout.

## Order of work

1. Loader: new layout, named fonts and colours, `extends` with cycle check, zip and directory packs, file name against manifest, one pack per name, missing-font warning. Tests first.
2. `--theme NAME[@VERSION]` and `--theme-dir`, the pack's fonts and images reaching the renderer (the request carries them as data); `theme check` loads fonts and images; `theme show`.
3. `theme init`, `pack`, `unpack`.
4. Inline attribute overrides, then roles.
5. Fonts per element (the `font:` key on every text element).
