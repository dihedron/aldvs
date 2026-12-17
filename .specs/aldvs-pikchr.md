# Pikchr Diagrams (`B-61`)

- **Status:** Approved (2026-12-17)
- **Backlog item:** `B-61` (`.specs/aldvs-backlog.md`)
- **Related specs:** `.specs/aldvs-mermaid.md`, `.specs/aldvs-images.md`, `.specs/aldvs-barcodes.md`
- **Module:** `github.com/dihedron/aldvs`

---

## 1. Goals

1. Draw a [Pikchr](https://pikchr.org) diagram (the PIC-like language of the SQLite project) written in a document: as vectors in the PDF, as inline SVG in HTML and EPUB, and as SVG with a bitmap fallback in Word.
2. Use the syntax of Asciidoctor Diagram, so that a document stays portable: `[pikchr]` is not an extension and `--strict` accepts it.
3. Never let the source of a diagram crash, hang or inject markup into the output.

Non-goals: a block macro (`pikchr::file[]`), an inline form, dark mode, Asciidoctor Diagram's `format` and `svg-type` attributes.

## 2. Syntax

```asciidoc
.The formatter
[pikchr,width=60%,align=center,alt="Markdown source goes through the formatter to HTML and SVG"]
----
arrow right 200% "Markdown" "Source"
box rad 10px "Markdown" "Formatter" "(markdown.c)" fit
arrow right 200% "HTML+SVG" "Output"
----
```

- **Block:** A listing or literal block with the style `pikchr`, or a source block with the language `pikchr` (`[source,pikchr]`), is a diagram, as for Mermaid.
- **Attributes:** `width` scales the diagram. `align` is `left`, `center` or `right`, or the theme's image alignment when unset. `alt` is the text for a reader that cannot see the diagram. The title is the caption, and the diagram is numbered as a figure.
- **Failure:** A diagram that cannot be drawn is reported, and its source is shown as a listing.
- **Text renderer:** shows the source.

## 3. Design

- **Library:** `github.com/gopikchr/gopikchr` (MIT, pure Go, no dependencies), used unmodified. It is a translation of the C Pikchr.
- **`internal/pikchr`:**
  - `Draw(src)` returns the SVG, or an `*Error` with a code:
    - `pikchr.limit`: the source is over 64 KiB.
    - `pikchr.invalid`: Pikchr's own message, as plain text, trimmed.
    - `pikchr.panic`: the library panicked; the panic is recovered.
    - `pikchr.markup`: the SVG is not well-formed XML.
  - `Cache` keeps one result per source and refuses the 65th different diagram of a document (`pikchr.limit`).
- **`pkg/svgreader`:** a font size is resolved against the size the element inherits:
  - `initial` and `medium` are 16; the other CSS keywords take the CSS scale.
  - `%` and `em` scale the inherited size.
  - Absolute units are converted.
  - A size that cannot be read keeps the inherited one.
  - With no size at all, a text is 12, as before.

  Pikchr writes `font-size:initial` on its `<svg>` and percentages on its texts, and lays the text out for a 16 px font.
- **PDF:** a figure through the picture path of images, as for codes; in an AsciiDoc table cell too. Warning `pdf.pikchr` when the SVG cannot be read.
- **HTML and EPUB:** the SVG inline, with `role="img"`, `aria-label` (alt, else the title, else "Diagram") and the width in its style.
- **DOCX:** the SVG with the bitmap of `pkg/svgreader`. The bitmap has no text, because the rasteriser draws none; Word shows the SVG.

## 4. Threat model

| ID | Threat | Mitigation |
| --- | --- | --- |
| T-PK-01 | A source makes the translation from C index out of range or overflow its parser stack (two known cases, found by fuzzing). | `Draw` recovers the panic and reports `pikchr.panic`; `FuzzDraw`. |
| T-PK-02 | CPU or memory exhaustion (macro expansion, huge coordinates, many diagrams). | 64 KiB source; the library stops at 100,000 tokens, macro expansions included; 64 diagrams per document; svgreader's `MaxElements` and `MaxInputBytes`; the picture is clamped to the column. |
| T-PK-03 | Markup injection when the SVG is inlined in HTML, EPUB or Word: Pikchr escapes `<`, `>` and a bare `&` in text, but passes on what looks like an entity, so `&bogus;` makes the SVG ill-formed. | The SVG must be well-formed XML (`pikchr.markup`), and its root must be `<svg>`. Pikchr's attributes are numbers and colours it computes. |
| T-PK-04 | Process exit: the library calls `os.Exit` in `pik_breakpoint`. | That call cannot be reached: it needs `z[2]=='X'` after the comment matched `#breakpoint`. A test feeds `#breakpoint`. |
| T-PK-05 | A diagram without text for a reader that cannot see it. | `alt`, else the title, else "Diagram"; the PDF/UA Figure tag of pictures. |

## 5. Limits

| Limit | Value |
| --- | --- |
| Source of one diagram | 64 KiB |
| Different diagrams in a document | 64 |
| Tokens, macro expansions included (library) | 100,000 |

## 6. Acceptance criteria

1. A `[pikchr]` block is drawn as a vector figure with its caption in the PDF, and its text is drawn at Pikchr's size.
2. An invalid source gives `pikchr.invalid` with Pikchr's message, and the source is shown.
3. The two known panicking inputs give `pikchr.panic`, and the document is produced.
4. A diagram in an `a|` table cell is drawn.
5. HTML and EPUB inline the SVG with `role="img"`; the EPUB XHTML is well-formed; diagrams are numbered as figures.
6. DOCX embeds the SVG, with its caption.
7. `--strict` accepts `[pikchr]`.

## 7. Decisions

- Unmodified module rather than a copy: two bugs did not justify maintaining 8,700 lines. Both are reported upstream.
- All renderers, since Pikchr gives SVG directly. Mermaid stays PDF-only for now.
- The font-size fix is in svgreader, for every SVG, not a rewrite of Pikchr's output.
