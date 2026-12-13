# aldvs: the HTML renderer (`html5`)

- **Document version:** `0.1.0`
- **Status:** Built (`pkg/render/html`): standalone and embedded pages, the markup of section 4, docinfo, stylesheets (`:linkcss:`, `:copycss:`, `:stylesdir:`), `:data-uri:` for pictures, MathML/MathJax/source formulas, Chroma colours (class names of Pygments, `:chroma-css: style`), the TOC placements, icons, footnotes, the index, `lof`/`lot`, right to left, the theme (`html:` CSS file). Decisions taken as recommended: own default stylesheet, webfonts off, table layout for admonitions, MathML for formulas. Not built: see section 12. It answers B-06 and FR-16 to FR-18 of `aldvs_specification.md`.
- **Module:** `github.com/dihedron/aldvs`

## 1. What it is

A renderer, `-b html5` (also chosen by the `.html` extension), in `pkg/render/html`, behind the same `Renderer` interface as `pdf`, `docx` and `text`. It writes semantic HTML5 with the **element structure and CSS class names of Asciidoctor's `html5` converter** (FR-16), so that the many stylesheets, docinfo files and scripts written for Asciidoctor keep working. It has no dependency beyond the ones aldvs has (Chroma for colours, the MathML that the PDF renderer already makes for formulas).

Compatibility is with the *output markup*, not with Asciidoctor's Ruby API. Where Asciidoctor's markup is poor (tables for layout, missing landmarks) aldvs keeps the class names and structure and adds only attributes (`role`, `aria-*`, `lang`, `dir`) that do not break a stylesheet.

## 2. Goals and non-goals

Goals:

- the same `div.sect1`, `div.paragraph`, `div.listingblock`, `table.tableblock`, `div.admonitionblock`, `div#toc.toc` ... structure as Asciidoctor 2.x, checked by differential tests (section 9);
- a standalone page (`<!DOCTYPE html>`) or an embedded fragment (the body content only);
- every customisation point of Asciidoctor that authors use (section 5), with the same names and the same behaviour;
- accessibility, right-to-left, and reproducible output.

Non-goals for the first version: Asciidoctor's *converter API* (custom converters in Ruby; section 5.9 has the Go analogue, as a later step); Slim/ERB templates; the `html5s` or `revealjs` variants; bundling JavaScript other than what the document asks for; a dev server or live reload.

## 3. Standalone and embedded

| Mode | Chosen by | Output |
| :--- | :--- | :--- |
| standalone (default) | nothing | full page: `<html lang dir>`, `<head>` (charset, viewport, generator, title, description, author, keywords, copyright, styles, favicon, docinfo head), `<body class="article|book|manpage …">`, header, content, footer |
| embedded | `-O embedded=true`, or `:embedded:` set by the caller, or `-s` (as `asciidoctor -s`) | the content only: no `html`, `head`, `body`, header, footer or title; the TOC only if `:toc: macro` or `preamble` places it; no stylesheet, no docinfo |

`-s` is the Asciidoctor spelling and is kept as an alias of the option; the option name is decided with B-36.

## 4. What each element becomes

The table lists the source and the markup; the class names are Asciidoctor's. Anything not listed follows Asciidoctor's converter.

| Element | Markup |
| :--- | :--- |
| document header | `<div id="header"><h1>`, `div.details` (author, `revnumber`, `revdate`, `revremark`), TOC when `:toc:` is `auto`/`left`/`right` |
| sections | `div.sect1` > `h2` + `div.sectionbody`, down to `sect5` (`h6`); a book's parts use `h1.sect0`; discrete headings `h2.discrete` |
| paragraphs, lead, literal | `div.paragraph > p`, `p` with `role`, `div.literalblock > div.content > pre` |
| lists | `div.ulist > ul`, `div.olist.arabic > ol` (`start`, `reversed`, `type`), `div.dlist > dl`, `div.qlist.qanda`, `div.hdlist`, checklists (`<input type="checkbox" disabled>` with `:icons: font`, `&#10003;` otherwise) |
| admonitions | `div.admonitionblock.note > table > tr > td.icon + td.content`, as Asciidoctor (a `div` layout is an option, `html.admonition=div`) |
| listing, source | `div.listingblock > div.content > pre.highlight > code[data-lang]`; callouts `<b class="conum">(1)</b>` and `colist` |
| quote, verse, sidebar, example, open | `div.quoteblock > blockquote` + `div.attribution`, `div.verseblock`, `div.sidebarblock`, `div.exampleblock`, `div.openblock` |
| tables | `table.tableblock.frame-all.grid-all.stretch`, `colgroup`, `thead`, `th.tableblock.halign-left.valign-top`, `colspan`/`rowspan`, `<caption class="title">`; no `<font>`, widths in `%` |
| images | `div.imageblock > div.content > img` (with `alt`, `width`, `height`, `loading`), `div.title`; `link=` wraps in `a.image`; inline `span.image`; SVG as `<img>`, `<object>` or inline by `opts=inline\|interactive` |
| audio, video | `div.audioblock > audio`, `div.videoblock > video` or an `iframe` for YouTube and Vimeo (see section 7: `safe` mode) |
| inline marks | `strong`, `em`, `code`, `mark`, `sub`, `sup`, `span.role`, `kbd` and `span.menuseq` with `:experimental:`, `a`, `a.bare`, `b.button` |
| anchors and xrefs | `id` on the element, `<a href="#id">`; `:sectanchors:` adds `a.anchor`, `:sectlinks:` wraps the title in `a.link`; xrefs between files keep `.html` through `:outfilesuffix:` |
| footnotes | `sup.footnote > a#_footnoteref_1`, and `div#footnotes` at the end with `div.footnote#_footnotedef_1`; a repeated footnote is `sup.footnoteref` |
| TOC | `div#toc.toc > div#toctitle` + `ul.sectlevel1`, depth `:toclevels:`; `:toc: left\|right` adds `toc2`/`toc-left`/`toc-right` on `body` as Asciidoctor; `macro` and `preamble` place it |
| formulas | `div.stemblock > div.content` and `span.stem` with **MathML** (`<math>`), see section 6.3 |
| index | `div.index`-style list from `index::[]`, `a#_indexterm_N` anchors; the `[index]` section as `div.sect1.index` |
| aldvs extensions | `lof::[]` and `lot::[]` give `div.lof` and `div.lot` lists linked to the captions; `pagebreak-odd::[]` gives `div.page-break` (`break-before: right` in print CSS); `[footnote#id]` blocks go to `div#footnotes` with their blocks intact (this is better than the PDF: no page to put them on) |
| page break (`<<<`) | `<div style="page-break-after: always"></div>` as Asciidoctor; also gets `class="page-break"` |
| unknown node | its text in a `span`, and one diagnostic `html.unsupported` (FR-15) |

Text is escaped everywhere (INV-6); the only unescaped text is a passthrough (`++++`, `pass:[]`, `+++`), which is a language feature.

## 5. Customisation

Everything an author or a site can do to Asciidoctor's HTML, and how aldvs does it. Attribute names are Asciidoctor's. All of these attributes are ordinary document attributes: they can be set in the header, on the command line (`-a name=value`) or by the caller, as in Asciidoctor, and the locks of INV-6/T-06 apply (an attribute locked from the command line cannot be changed by the document).

### 5.1 Docinfo: injecting content

Docinfo files are snippets that the converter copies into fixed places of the page. They are the way to add analytics, a favicon, a custom font, a banner, a copyright footer, or a preamble to every page.

| File | Goes | Slot |
| :--- | :--- | :--- |
| `docinfo.html` | shared | the end of `<head>` |
| `docinfo-header.html` | shared | right after `<body>` opens and the header `div`, before the content |
| `docinfo-footer.html` | shared | the end of `<body>`, before `</body>` |
| `<basename>-docinfo.html`, `<basename>-docinfo-header.html`, `<basename>-docinfo-footer.html` | private to one document, `<basename>` being the document's file name without the extension | the same slots |

The attribute `:docinfo:` chooses which are read, as in Asciidoctor:

- `private` (the old `docinfo` set with no value is `private`): the private files only;
- `shared`: the shared files only;
- `private-head`, `private-header`, `private-footer`, `shared-head`, `shared-header`, `shared-footer`: one slot of one kind;
- a comma separated list of any of the above: `shared,private-footer`;
- unset: none. **Off by default.**

`:docinfodir:` is the directory the files are read from (default: the directory of the document; a relative value is relative to it). `:docinfosubs:` is a comma separated list of substitutions applied to the content (default none; `attributes` is the usual one, so that `{doctitle}` and `{revnumber}` work in a snippet). The order inside a slot is: shared first, private second.

All docinfo reads go through `Host.Asset` (FR-14), so the safe mode decides (section 7): at `safe` and above only files inside the document's directory tree are read, and a docinfo file never reads outside it.

A docinfo extension for the other formats is **not** in this step: `docinfo` for PDF and docx has no meaning here; the same names for them are left to their own specs.

### 5.2 Stylesheets

| Attribute | Effect |
| :--- | :--- |
| none | the default stylesheet, embedded in a `<style>` in `<head>`. It is the **default HTML theme** (FR-34): a complete, commented CSS file that `aldvs theme show --format html` prints (it is Asciidoctor's default, re-created under its MIT licence, with the Google web fonts removed: see `:webfonts:`) |
| `:stylesheet: custom.css` | that file replaces the default one |
| `:stylesheet!:` (unset) | no stylesheet at all (a set but empty value is the default one, as in Asciidoctor) |
| `:stylesdir: dir` | where `:stylesheet:` is looked for (default: the directory of the document; a URL is allowed when `:linkcss:` is set) |
| `:linkcss:` | `<link rel="stylesheet">` instead of `<style>`; the default stylesheet is then written next to the output as `asciidoctor.css` (aldvs: `aldvs.css`, and `asciidoctor.css` is accepted as the name of the default when `:stylesheet: asciidoctor.css` is given) |
| `:copycss:` | with `:linkcss:`, copy the stylesheet to the output directory (default on for the default stylesheet, off for a named one; `:copycss!:` stops it); goes through `Host.Create` |
| `:data-uri:` | images and the stylesheet are embedded as `data:` URIs (section 5.7) |
| `:webfonts:` | Google fonts link; Asciidoctor's default is on. aldvs: **off by default** (no request to a third party from a document, privacy); `:webfonts:` set to a value or empty turns it on, as in Asciidoctor, and a value names the families to load |
| `:max-width: 62.5em` | adds `style="max-width: …"` to `body` as Asciidoctor does |
| `:toc-class`, `:sectnumlevels`, `:sectnums:`, `:linkattrs:` | as Asciidoctor |

The theme of the HTML renderer is the look of `theme.yaml` and, optionally, a CSS file (FR-17). **The look is written once.** The renderer reads, from the merged theme, the colours (`colours:` and the colours of `pdf.text`, `pdf.block.heading`, `pdf.block.code`, `pdf.block.border-colour`, `pdf.block.table` and `pdf.block.admonition.kinds`), the sizes (`pdf.text.size` and `leading`, `pdf.title.size`, `pdf.block.heading.levels`, as `em` of the text size) and the fonts (`pdf.text.font`, the heading font and the code font, through an optional `family:` of the font in `fonts:`, since the page does not carry font files). It writes what differs from the default theme as custom properties (`--fg`, `--bg`, `--h2`, `--font-body`...) in a `:root` rule that comes after the default stylesheet and before the CSS file; `default.css` reads them with its own values as fallbacks. A theme that changes no value writes no rule. A change to any colour writes them all with `color-scheme: light`, so the dark scheme never mixes with them. Page keys (margins, running heads) have no HTML meaning and are ignored. The CSS file below is the escape hatch for what yaml cannot say. In a pack, `theme.yaml` names it: `html: style.css` (`aldvs-themes.md`, "One style file for each renderer"). Built already: the stylesheets of a theme and of the themes it extends are put together, the parent's first, in `Resolved.CSS`, and `theme check` refuses a file with unbalanced braces or a `</style`. The renderer embeds that CSS in place of the default stylesheet's rules it overrides: the default stylesheet comes first, then the CSS of the theme, so that the theme only writes what it changes (`:stylesheet:` in the document replaces both, as above). A theme that needs fonts lists them in `fonts:` of `theme.yaml` as for the other formats and refers to them in `@font-face` rules by `url(fonts/NAME.ttf)`; the renderer writes them beside the output (or embeds them with `:data-uri:`). The head, header and footer snippets of a theme are not part of the theme: they are docinfo, per document or shared (5.1). `--theme` for `html5` also takes a bare `.css` file. A pack is the way a site ships one look for all its documents; docinfo is the way one document adds to it.

### 5.3 Header, footer, title

| Attribute | Effect |
| :--- | :--- |
| `:noheader:` | no `div#header` (the title, details and the TOC placed in it) |
| `:nofooter:` | no `div#footer` (the version and last-updated lines) |
| `:notitle:` | no `h1` in the header (the default when `:embedded:`); `:showtitle:` the opposite |
| `:title:` / `:doctitle:` | `<title>` text (default: the document title, else `Untitled`) |
| `:last-update-label:`, `:version-label:` | the footer's wording (translated by `:lang:`) |
| `:description:`, `:keywords:`, `:author:`, `:copyright:`, `:authors:` | `<meta>` tags in `<head>` |
| `:favicon:` | `<link rel="icon">`; set to a path or URL, or empty for `favicon.ico` beside the document; with `:data-uri:` it is embedded |
| `:lang:` | `<html lang>`; the label language of `pkg/locale` (the PDF's rule), and `dir="rtl"` on `html` for Arabic and Hebrew (`aldvs-rtl.md`) |
| `:docdate:`, `:doctime:`, `:localdate:` | as in the document model; `SOURCE_DATE_EPOCH` fixes them (section 8) |
| `:outfilesuffix:` | the suffix used in cross-document links (default `.html`) |

### 5.4 Table of contents

`:toc:` takes `auto` (the same as set with no value: in the header), `preamble` (after the preamble), `macro` (where a `toc::[]` block stands), `left` and `right` (a fixed sidebar: Asciidoctor's `toc2` layout, CSS only), or is unset. `:toclevels:` (default 2), `:toc-title:`, `:toc-class:` and `:toc-position:` (the older spelling) are read. With `toc::[]` an author may place a second one with its own `levels=`.

### 5.5 Icons, callouts and keyboard

| Attribute | Effect |
| :--- | :--- |
| `:icons:` unset | text labels (`Note`, `Tip`) |
| `:icons:` empty or `image` | `<img src="{iconsdir}/icons/note.png">`; `:iconsdir:` and `:icontype:` (default `png`) as Asciidoctor; icons are not shipped: a missing file is the author's business, and with `:data-uri:` a missing one is a warning `html.icon` |
| `:icons: font` | `<i class="fa icon-note" title="Note">` with Font Awesome 4 class names; the font itself is loaded from a CDN **only** when `:iconfont-remote:` is set (default off, as for web fonts); `:iconfont-cdn:`, `:iconfont-name:` and `:iconfont-stylesheet:` as Asciidoctor |
| `:icons: emoji` | (aldvs addition, no network, no font) the admonition emoji; other processors read it as `image`, so it is an attribute, not an extension (`aldvs-extensions.md` §2) |
| `:experimental:` | `kbd:[]`, `btn:[]` and `menu:[]` macros |

### 5.6 Syntax highlighting

`:source-highlighter:` selects: `chroma` (aldvs's own, the default: server-side, no JavaScript), `highlight.js`, `prettify`, `coderay`, `pygments`, or `rouge`. For `chroma` the markup is Pygments-compatible, so that `pygments.css` or `rouge.css` themes work. Two ways, as in Asciidoctor:

- `:chroma-css: class` (default): `<span class="k">`, and a stylesheet of the classes is added to the page (embedded or linked with `:linkcss:`);
- `:chroma-css: style`: inline `style=` attributes, so that a fragment or an e-mail does not need a stylesheet.

`:chroma-style:` names the Chroma style (default `github`; `:pygments-style:` is read as a synonym). For the other highlighters aldvs only writes what they need: the `<script>`/`<link>` lines for highlight.js and prettify load from a CDN (`:highlightjsdir:`, `:highlightjs-theme:`, `:prettifydir:` as Asciidoctor), and **only with `-O allow-remote-scripts=true`** or when the document sets `:highlightjsdir:` to a local path (section 7). `coderay`, `pygments` and `rouge` run in Ruby and are not available: asking for one is the diagnostic `html.highlighter` and the fallback is `chroma`. `:source-linenums-option:` (`linenums`) and `:linenums:` give line numbers, as table or inline lines (`:chroma-linenums: table|inline`, default `inline`).

### 5.7 Images, `data-uri` and assets

`:data-uri:` embeds images (`png`, `jpeg`, `gif`, `svg`, `webp`), the favicon, the stylesheet and docinfo-referenced assets of the document as `data:` URIs, so that the page is a single file. It is subject to the same limits as the other readers (FR-14: size and count; one image over the limit is left as a link and reported). Remote images are fetched **only** with `-a allow-uri-read` and `safe=unsafe` (INV-5, T-02), as in Asciidoctor.

`:imagesdir:` is the image directory, as in the other renderers. Without `:data-uri:` aldvs does **not** copy images next to the output (Asciidoctor does not either): relative `src` values stay relative. An option, `-O copy-images=true`, copies local images to `<output dir>/<imagesdir>/` through `Host.Create` (a convenience for `site` use, not Asciidoctor behaviour).

### 5.8 Math

`:stem:` (and `stem`/`latexmath`/`asciimath` blocks) has three outputs, chosen by `-O stem=mathml|mathjax|source` (default `mathml`):

- `mathml`: aldvs converts AsciiMath and LaTeX to presentation MathML (the converters of `pkg/render/pdf/asciimath` and `mathtex`, moved to a shared package) and writes `<math display="block">`. **No script.** Modern browsers render it natively;
- `mathjax`: as Asciidoctor: `\(…\)`, `\[…\]` and `$$…$$` delimiters, and the MathJax `<script>` (CDN by default, `:mathjax-url:`, loaded only when the formula is present; without `-O allow-remote-scripts=true` only when `:mathjax-url:` is a local path, section 7);
- `source`: the formula in a `<code>` as written (a fallback when a formula cannot be converted).

A formula that cannot be read gives the diagnostic of the PDF (`pdf.math` is renamed to the shared `math.unreadable`) and the source in `<code>`.

### 5.9 Hooks and templates

Asciidoctor's *converter* customisation (a template directory `-T dir`, one file for each node, in Slim, ERB or others) has its analogue here, **as a later step** (it is the largest of these items, and the docinfo and theme above cover most uses):

- **Step 1 (this spec): none.** No Go templates, no plug-ins (`aldvs-extensions.md` §9: no plug-in route).
- **Step 2 (to be decided, 9.6): `-O templates=dir`**, a directory of Go `html/template` files named for Asciidoctor's node names (`paragraph.html`, `section.html`, `listing.html`, ...), each overriding one node of section 4. The template gets the node of the ASG and a few helpers (`.Attr`, `.Content`, `.Title`, the escaping ones). It is the safe route: Go's `html/template` escapes for context; the template runs inside the process like a renderer and is therefore *trusted input*, read through `Host.Asset` (T-07) and refused at `safe` or above unless the directory is inside the document's tree.

### 5.10 Other places an author can change the page

| What | How |
| :--- | :--- |
| `role=` and `id=` on any block or inline | `class` and `id`, as Asciidoctor; `[.role]` shorthand |
| `[%hardbreaks]`, `[%nowrap]`, `[%autowidth]`, `[%header]`, `[cols=…]`, `[frame=…]`, `[grid=…]`, `[stripes=…]` | the same options and the same classes (`stripes-even`, `frame-ends`) |
| `:hardbreaks-option:`, `:sectids!:` | read, as Asciidoctor |
| `<head>` lines per run | `-O head='<meta …>'` (aldvs addition): a snippet in the `head` slot (5.1) for scripts that build many pages with one value |
| passthrough blocks | raw HTML in the page; the author's responsibility (T-05) |
| a custom `<body>` class | `:docrole:` and `:body-class:` (`body` gets `class="article <docrole>"`) |

## 6. Output details

### 6.1 Structure of a standalone page

```html
<!DOCTYPE html>
<html lang="en" dir="ltr">
<head>
<meta charset="UTF-8">
<meta http-equiv="X-UA-Compatible" content="IE=edge">     <!-- kept as Asciidoctor; see 9.9 -->
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<meta name="generator" content="aldvs 0.8.0">
<title>…</title>
<style>/* theme */</style>
<!-- docinfo.html -->
</head>
<body class="article">
<div id="header">…</div>
<div id="content">…</div>
<div id="footnotes">…</div>
<div id="footer">…</div>
<!-- docinfo-footer.html -->
</body>
</html>
```

### 6.2 Identifiers, anchors and numbering

Section ids are Asciidoctor's (`_section_title`, `:idprefix:`, `:idseparator:`), the same ones the PDF renderer gives for its internal links, so a link to `#_introduction` works in both. Section numbers are text in the heading (`<h2 id="_x">1. Title</h2>`) when `:sectnums:` is set, as in the PDF and Word renderers (shared code, `pkg/render/common`: `NumberSections`, `AppendixPrefix`, `Discrete`).

### 6.3 Accessibility and language

`lang` and `dir` on `html`; landmark roles on `header`, `main` (the content `div`) and `footer` (as attributes, without changing the `div`s); `alt` on every image (empty for a decorative one, 9.7); table header cells are `th` with `scope`; the TOC is a `nav` role; `<caption>` for table titles; the skip link is not added by default (`:skip-link:` adds `a.skip-link` for those who want it). Heading levels follow the section nesting and are not skipped.

### 6.4 Right to left

`dir="rtl"` on `html` when the language is right to left (`common.IsRTL`), and `dir="auto"` on a paragraph, a list item and a cell whose first strong character is the other direction, so that an Arabic quote in an English page reads right. Logical CSS properties (`margin-inline-start`, `text-align: start`) replace `left` and `right` in the default stylesheet, and a stylesheet that uses `left` and `right` is the author's business.

### 6.5 Size and speed

NFR-1: a 10 000 line document converts in under 200 ms. The renderer writes through one `bufio.Writer` into a `Host.Create` file, does a single walk of the ASG, and does the footnote and TOC collections in the first walk (`collect`, as docx). Chroma is created once for each style.

## 7. Safe mode and security

The rules of T-05 and INV-6, applied to each customisation:

| Feature | `unsafe` | `safe` | `server` | `secure` |
| :--- | :--- | :--- | :--- | :--- |
| docinfo files | read | read inside the document's tree | not read | not read |
| `:stylesheet:` file / `:stylesdir:` | read | read inside the tree | the default only | the default only |
| `:linkcss:` and `:copycss:` | yes | yes | no (linkcss is forced, copy refused) | `:linkcss:` forced |
| `:data-uri:` | yes | local images inside the tree | no | no |
| remote images (`allow-uri-read`) | if set | no | no | no |
| `<script>` from a CDN (MathJax, highlight.js, prettify) | with `-O allow-remote-scripts=true` | the same | the same | the same |
| passthrough | as written | as written | as written | as written (language feature, OI-4) |
| `javascript:` and `data:` links in `link:` | refused at `safe` and above, as for all renderers | | | |
| `-O templates=` | yes | in the tree | no | no |

The safe mode does not reach the renderers, so remote scripts follow the renderer option `allow-remote-scripts` (default `false`) in every mode: without it only a script at a local path is linked, and a remote one is the diagnostic `html.script` (AUD-02). A refused feature is a diagnostic (`html.safe`) that names the attribute and the mode, never a silent skip. The values of attributes written into the page (`:favicon:`, `:iconsdir:`, `:docinfodir:` ...) are escaped for the attribute context. Docinfo content is trusted text (that is what it is for): it is copied byte for byte, with only the substitutions the document asks for in `:docinfosubs:`, and it never is read when the mode forbids it, so that a document cannot give itself a script the operator did not allow. The attribute `:docinfo:` and the others of this section are locked by `-a name@` on the command line (T-06).

The mode names above are those of the model; the exact table is checked against `aldvs_specification.md` section on safe modes when it is built.

## 8. Reproducibility

The same document, theme, options and `SOURCE_DATE_EPOCH` give the same bytes: no time stamp but `:docdate:`/`:doctime:`/`:localdate:`, no random ids, maps walked in sorted order, Chroma styles by name. Standalone pages carry no build path.

## 9. To be decided

1. **Default stylesheet.** Recommended: write one with the Asciidoctor class names, in CSS of our own (logical properties, `prefers-color-scheme`, print styles), instead of copying Asciidoctor's (it is MIT, so copying is legal, but it uses fixed `left`/`right` and web fonts). Differential tests compare the markup, not the look. Alternative: copy Asciidoctor's `asciidoctor-default.css` as it is, with the licence line, and add only an RTL and a dark block.
2. **`:webfonts:` default.** Recommended off (no request to Google from a document). Asciidoctor's default is on; a document that depends on it must set it.
3. **Admonition layout.** Table (Asciidoctor, works with every existing stylesheet) or `div` (cleaner)? Recommended: table, with `-O html.admonition=div`.
4. **MathML default for `stem`.** Recommended `mathml` (no script, works offline). MathJax stays available.
5. **Pygments-compatible class names for Chroma.** Chroma's own class names differ from Pygments's (`.chroma .k` against `.highlight .k`). Recommended: emit `class="highlight"` on the `pre` and Pygments names, so that existing `pygments.css`/`rouge.css` themes apply; a small map is cheaper than a second stylesheet format.
6. **Templates (5.9).** Recommended: not in the first version. Docinfo, theme `head`/`header`/`footer` slots and `-O head=` are enough to inject a custom preamble, a banner or analytics; a node template is for a site that wants to change the markup itself, and the first user decides its shape.
7. **Decorative images.** Recommended `[opts=decorative]` giving `alt=""` and `role="presentation"`, an attribute and so not an extension.
8. **Where the lists `lof` and `lot` link.** Recommended: to the captions (`id` on each, `_figure_N`), with the same numbers as the PDF.
9. **`X-UA-Compatible`.** Recommended: drop it (it has been dead since IE11); the differential tests ignore the line either way.
10. **First version's scope.** Recommended order: standalone page, sections, paragraphs, inline marks, lists, links and anchors; then tables, images, admonitions, quotes, source with Chroma; then the TOC, footnotes, index, `lof`/`lot`; then the stylesheet, `:linkcss:`/`:copycss:`, docinfo, theme slots; then formulas, `:data-uri:`, icons; then right to left and the rest of the options; templates later.

## 10. Where it goes in the code

| Where | Change |
| :--- | :--- |
| `pkg/render/html` (new) | `Renderer` (`Info` name `html5`, options `output`, `embedded`, `stem`, `head`, `copy-images`), a walk with one file for each family of elements (`body.go`, `inline.go`, `list.go`, `table.go`, `image.go`, `toc.go`, `footnote.go`, `math.go`, `highlight.go`, `docinfo.go`, `style.go`, `page.go`) |
| `pkg/render/html/default.css` (embedded) | the default theme (`Themer`: `ThemeFormat` is `css`, `DefaultTheme`, `CheckTheme` parses the CSS with a tokenizer and reports the line and column of an unbalanced block; it does not validate properties) |
| `pkg/render/common` | already shares the numbering; the MathML converters (`asciimath`, `mathtex`) move here from `pkg/render/pdf` |
| `pkg/theme` | done (#123): the `html:` key names a CSS file; `Resolved.CSS` |
| `internal/renderers` | register `html5` (AC-05: `aldvs renderer list` shows it) |
| `internal/command/document` | `-b html5`, `.html` and `.htm` as output extensions |
| docs | the manual: a chapter with the docinfo and attribute tables; README; known limitations |

## 11. Tests

- **Differential tests** (the specification's golden files): the same AsciiDoc through Asciidoctor (pinned version) and aldvs; the HTML normalised (attribute order, whitespace, the `meta generator`, the `X-UA-Compatible` line) and compared. A table of known differences in the test lists each on purpose (MathML for `stem`, `class="highlight"`, added `aria-*`).
- **Conformance suite** (FR-24): unknown node, limits, cancelled context, determinism; the default CSS theme compiles.
- **Well-formedness**: every output parses with `golang.org/x/net/html` (already a dependency? to be checked; if not, `encoding/xml` on the XHTML-clean subset) and every `href="#x"` has an `id="x"`.
- **Customisation**: each row of 5.1 to 5.5 has a test (docinfo shared, private, each slot, `:docinfodir:`, `:docinfosubs:`; stylesheet default, custom, none, linked and copied; `:noheader:`, `:nofooter:`, `:embedded:`; TOC placements; icons; `:data-uri:`); the safe-mode table of section 7 is a table-driven test, with one case for each cell, checking the diagnostic.
- **Security**: a document whose text, attribute values, alt text, link targets and docinfo (with docinfo off) carry `<script>`, `"><img onerror>`, `javascript:`; the output holds none of them unescaped, except passthroughs.
- **Accessibility**: `lang`, `dir`, `alt`, `th scope` present in the showcase output.
- **Showcases**: `book.adoc`, `article.adoc` and `article-rtl.adoc` convert to `build/html/` with no diagnostic that the PDF renderer does not also give; `make showcase` builds them; opened by hand in a browser.
- **Reproducibility**: same bytes for the same input and `SOURCE_DATE_EPOCH`.

## 12. Built, and not

Built as specified, except: `:docinfo-header` goes right after `<body>` and before the header `div`, as in Asciidoctor (not after the header). Done: every row of 5.1 to 5.8 but the following. Built since: `-O copy-images=true`; `:data-uri:` for the favicon; the highlight.js and prettify highlighters (the code is left plain with the classes the scripts read, and the page links the script and style from `:highlightjsdir:`/`:prettifydir:` or a CDN: the author's choice); the font icons (`:icons: font` links Font Awesome 4.7 from a CDN, or `:iconfont-name:` in `:stylesdir:` with `:iconfont-remote!:`); YouTube and Vimeo iframes (`poster=youtube|vimeo`); `[horizontal]` lists; `:skip-link:`. Not built, and why: `-s` (use `-O embedded=true`; the name is B-36's); inline and interactive SVG (`opts=inline` would put the author's file, scripts included, into the page); `:docinfosubs:` other than `attributes`; templates (5.9, step 2: Asciidoctor's are Ruby Tilt templates, which nothing here can load); the differential tests against Asciidoctor (section 11: they need Ruby and Asciidoctor on the machine, and neither was available; the tests check the markup by reading). The page was looked at in Chrome (the showcases, `make showcase`, `build/html`), in a left to right and a right to left document.
