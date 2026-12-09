# aldvs: the EPUB renderer (`epub`)

- **Document version:** `0.1.0`
- **Status:** Built (`pkg/render/epub`) with the recommendations of section 10, except what section 11 lists. It answers B-42.
- **Module:** `github.com/dihedron/aldvs`

## 1. What it is

A renderer, `-b epub` (also chosen by the `.epub` extension), in `pkg/render/epub`, behind the same `Renderer` interface as `pdf`, `docx`, `html5` and `text`. It writes **EPUB 3.3**: a zip of XHTML chapters, a package document, a navigation document, one style sheet, the pictures and, when asked, the fonts. It is the HTML renderer's output, cut into chapters and packaged; it does not have a second translation of the document tree.

Not in this step: fixed layout, media overlays, audio and video, scripts, DRM, MOBI/KF8 (a reader that needs it converts the EPUB).

## 2. How it is built

1. **The body is the HTML renderer's.** `pkg/render/html` gets an exported `Fragment` entry (the body of one section, with the ids, footnotes and cross references of the whole document) and an `xhtml` mode. The EPUB renderer calls it for each chapter. The markup, the classes, MathML, chroma colours, callouts, tables, admonitions, `[horizontal]` lists and the shared theme look (`theme.Look`, `vars.go`) are the same as in the HTML output.
2. **XHTML** is made from the HTML renderer's output in `pkg/render/epub` (a pass that closes void elements and writes boolean attributes), not by a mode of the HTML renderer. It is what an XML parser reads: void elements closed (`<br />`), boolean attributes written out (`controls="controls"`), `&nbsp;` as a number, the namespaces on `<html>`. A passthrough (`++++`, `pass:[]`) is the author's own markup: each page is parsed as XML, and a page that is not well formed stops the conversion with the file and the place, because one bad page makes a reading system refuse the book.
3. **Chapters.** The document is cut at its level-1 sections (`-O split=1`, the default: each is a file, an article's `==` sections too; `-O split=0` is one file). A part (level 0) goes with the chapter that follows it. The header (title, author) and what comes before the first chapter (the preamble) are the first file, `title.xhtml`; `toc::[]` and `:toc:` write nothing, because `nav.xhtml` is the table of contents of an EPUB.
4. **References.** A first pass gives each id its file; an `xref:`, an index entry, `lof`, `lot` and a footnote reference are written as `chapter-03.xhtml#id`. An id that is not in the book is reported as in the HTML output.
5. **The package** is written by `zip` with a fixed time and a fixed order, so the same input gives the same bytes: `mimetype` first and stored (not compressed), then `META-INF/container.xml`, `OEBPS/content.opf`, `OEBPS/nav.xhtml`, `OEBPS/toc.ncx` (see section 10), the chapters, `OEBPS/style.css`, `OEBPS/images/…`, `OEBPS/fonts/…`.

## 3. The package document

| OPF | From |
| :--- | :--- |
| `dc:title` | the document title (with `:subtitle:` as a second, `title-type` subtitle) |
| `dc:creator` | `:author:` and `:authors:` (one element each; `:email:` is not published) |
| `dc:language` | `:lang:` (the document's language), else `en` |
| `dc:identifier` | `:identifier:`, else `urn:uuid:` v5 of the title and the authors, so that a rebuild is the same book |
| `dcterms:modified` | `:revdate:` if it is a date, else the build time is **not** used: the time of the source file, else `1970-01-01T00:00:00Z` (a reproducible build over a true date; see section 10) |
| `dc:publisher`, `dc:description`, `dc:subject`, `dc:rights` | `:publisher:`, `:description:`, `:keywords:` (one subject each), `:copyright:` |
| `meta property="schema:accessMode"` etc. | `textual`, and `visual` when there are pictures; `accessModeSufficient` `textual`; `accessibilityFeature` `structuralNavigation`, `tableOfContents`, `alternativeText` when every picture has one |
| `spine page-progression-direction` | `rtl` for a right to left language (`aldvs-rtl.md`), else not written |
| `manifest` | every file, with its media type; `properties="nav"`, `mathml`, `svg`, `cover-image` where they hold |
| `guide`/landmarks | in `nav.xhtml`: `cover`, `toc`, `bodymatter`, `index` |

## 4. The cover

`:front-cover-image: images/cover.png` (the name Asciidoctor EPUB3 uses) gives the cover: a manifest item with `cover-image`, and a `cover.xhtml` first in the spine that shows it. With no such attribute there is no cover and no file; aldvs does not draw one.

## 5. Contents of the pages

- **Navigation**: `nav.xhtml` holds the table of contents (`epub:type="toc"`, levels up to `:toclevels:`, default 2), and the landmarks. `:sectnums:` numbers are in the entries as in the text.
- **Semantics**: `epub:type` on what has one (`chapter`, `part`, `appendix`, `index`, `glossary`, `bibliography`, `footnote`, `noteref`, `tip`, `warning`...), and `role` attributes (`doc-chapter`...) for readers that use ARIA.
- **Footnotes** are `epub:type="noteref"` links to `epub:type="footnote"` notes, all in one file, `notes.xhtml`, so that reading systems show them as a pop-up; each note has a link back.
- **Pictures** are always put into the package (as `copy-images`), never linked on the web: a picture that cannot be read is reported and shown as its alternative text. SVG is a manifest item with `svg`; a bitmap fallback is not made. 
- **Formulas** are MathML (EPUB 3 reading systems must show it); there is no MathJax and no image fallback. `-O stem=source` writes the source.
- **Code** is coloured by chroma, with the classes; `highlight.js` and `prettify` are not available (they need a script), and the setting is reported once and ignored.
- **No scripts, no web fonts, no remote resources**: `:webfonts:`, `:icons: font` (the Font Awesome CDN) and `:skip-link:` have no meaning here; icons are text or pictures. A link to a web page stays a link.
- **Admonitions** use the `div` layout, not the table (a table is hard for a reader that reflows).

## 6. Style

One `style.css`: the default stylesheet of the HTML renderer without what is for a screen page (the `max-width` of the body, the fixed side table of contents, `:hover`, the dark scheme), then the custom properties of the theme (the same `themeVars`), then the CSS file of the theme (`html:` in `theme.yaml`; a theme may add an `epub:` key naming its own, which comes last). A reading system lets its user change the font and the size, so the sheet sets no `font-size` on the body and no fixed `line-height` unless the theme sets them.

Fonts: the theme's fonts are put into the package only with `-O embed-fonts=true`, as `@font-face` rules for the fonts that have a `family:`, because a reader usually prefers its own. The files are not obfuscated (the bundled fonts are under the SIL OFL).

## 7. Options

| Option | Default | Meaning |
| :--- | :--- | :--- |
| `output` | `document.epub` | the file |
| `split` | `1` | the section level at which a file is cut: `0`, `1`, `2` |
| `embed-fonts` | `false` | put the theme's fonts into the book |
| `stem` | `mathml` | `mathml` or `source` (not `mathjax`) |

## 8. Where it goes in the code

| Where | Change |
| :--- | :--- |
| `pkg/render/html` | `xhtml` mode; an exported entry that writes the body of a section; the id to file map |
| `pkg/render/epub` (new) | chapters, OPF, nav, NCX, zip, cover, style, options; registered in `internal/renderers` |
| `pkg/theme` | the `epub:` key (a CSS file, as `html:`), `Resolved.EPUBCSS` |
| `custom.mk` | the showcases also build `build/epub/aldvs-showcase-{book,article,article-rtl}.epub` |
| docs | the manual: a chapter "EPUB output"; README; the known limitations |

## 9. Tests

- the package is a zip whose first entry is `mimetype`, stored, with `application/epub+zip`; the bytes are the same on two runs;
- every XML file is well formed; every `href`, `src` and `idref` in the OPF, the nav and the pages names a file or an id that exists; ids are unique in a file; every manifest file is in the zip and every file in the zip is in the manifest;
- a book is cut as `split` says, the nav lists the sections, an `xref` across chapters points at the right file and id;
- a bad passthrough is left out with `epub.passthrough`; a picture that is not there is reported;
- right to left sets `page-progression-direction`;
- `ALDVS_EPUBCHECK=path/to/epubcheck.jar` runs the W3C EPUBCheck over the showcases (`java -jar`): the test is skipped without it, as `ALDVS_SOFFICE` is for Word. Java is on this machine; the jar is not, and aldvs does not fetch it.

## 10. Not decided

1. **A table of contents for old readers** (`toc.ncx`): EPUB 3.3 does not need it. Recommended: write it (a few dozen lines, and some e-readers still need it).
2. **`dcterms:modified`**: the format requires it, and a reproducible build must not use the clock. Recommended: `:revdate:` if present, else the modification time of the source file, else the epoch. Alternative: the clock, and a book that differs on every build.
3. **The default `split`.** Recommended: `1`.
4. **The cover:** only `:front-cover-image:`. A generated cover (title on a colour) is not proposed.
5. **EPUBCheck:** allowed to run when a jar is given; fetching it is not done here.
6. **Fonts**: off by default, as above; embedded fonts make a book a megabyte or more larger.
7. Whether the name of the renderer is `epub` or `epub3`: recommended `epub`, the version in the OPF.

## 11. Built, and not

Built as above: the package, the pages, `nav.xhtml` and `toc.ncx`, the metadata, the cover, pictures put into the package through the HTML renderer's `copy-images`, MathML, footnotes in `notes.xhtml`, `split` 0 and 1, right to left, a book that is the same bytes on every run, the showcases (`make showcase`, `build/epub`), and tests that read the package (zip layout, well-formed XML, manifest against the files, every link and id). Not built: `-O split=2`; fonts in the book (`embed-fonts`); the `epub:` key of a theme (the `html:` CSS file is used); the warning for a picture without an alternative text; audio, video and frames (they are left out with `epub.media`); EPUBCheck was **not run** (no jar on this machine; `ALDVS_EPUBCHECK` runs it), and no reading system was tried.
