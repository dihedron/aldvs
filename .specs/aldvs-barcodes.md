# QR Codes and Barcodes (`B-62`)

- **Status:** Approved (2026-12-17)
- **Backlog item:** `B-62` (`.specs/aldvs-backlog.md`)
- **Related specs:** `.specs/aldvs-extensions.md`, `.specs/aldvs-images.md`, `.specs/aldvs-pdf.md`, `.specs/aldvs-inline.md`
- **Module:** `github.com/dihedron/aldvs`

---

## 1. Goals

1. Draw a 2D code (QR, Data Matrix, Aztec, PDF417) or a 1D barcode (Code 128, Code 39, Code 93, EAN-8, EAN-13, Codabar, 2 of 5) from a text, URL or number written in a document, as vector shapes: sharp at any size in the PDF, SVG in HTML and EPUB.
2. Two names only: `qrcode` for the 2D codes and `barcode` for the 1D codes, the symbology chosen with `type`. A plain `[qrcode]` block is the syntax of [Asciidoctor Diagram](https://docs.asciidoctor.org/diagram-extension/latest/diagram_types/barcode/) and draws the same QR code there.
3. Refuse input that a symbology cannot encode with a clear diagnostic, and bound the work done on untrusted input.

### Non-goals

- Reading barcodes, or images of them.
- Asciidoctor Diagram's other notations: the block macro (`qrcode::data[]`), the names of each symbology (`[ean13]`, `code128::...[]`), `external`. A `[ean13]` block is an ordinary listing, as in any processor without Asciidoctor Diagram.
- Symbologies the library cannot draw: `bookland`, `code25iata`, `code128a`, `code128b`, `code128c`, `gs1_128`, `upca`.
- Raster output (`format=png`): codes are always vectors; `format` is ignored.

---

## 2. Syntax

### 2.1 Forms

```asciidoc
[qrcode,xdim=4,level=Q]
----
https://example.org/a?b=c
----

[barcode,type=ean13,height=60,text]
----
4006381333931
----

Scan qrcode:https://example.org[xdim=2] or barcode:4006381333931[type=ean13,height=20] at the till.
```

- **Block:** a listing (`----`) or literal (`....`) block with the style `qrcode` or `barcode`. Its lines, joined by `\n`, are the data; the trailing newline is not part of it. Positional attributes after the style are ignored (Asciidoctor Diagram reads them as the output file name and format).
- **Inline macro:** `qrcode:data[attrs]` or `barcode:data[attrs]`; the target is the data, after attribute references (`{name}`) are replaced. The code sits on the text's baseline, as an inline image. The target cannot hold a space, `[` or `]`: such data needs the block form.

A block title (`.Title`) makes the code a figure with a caption, numbered as images are. `id`, `role`, `align`, `width` and `alt` act as on an image (`.specs/aldvs-images.md`); `height` is the height of the bars (section 2.4), not of the picture.

### 2.2 Types

| Name | `type` | Data | Library call (`github.com/boombuler/barcode`) |
|---|---|---|---|
| `qrcode` | `qr` (default) | any UTF-8 text, up to the version 40 capacity at the chosen level | `qr.Encode(data, level, qr.Auto)` |
| `qrcode` | `datamatrix` | ASCII text | `datamatrix.Encode` |
| `qrcode` | `aztec` | bytes | `aztec.Encode(data, 23, 0)` |
| `qrcode` | `pdf417` | text | `pdf417.Encode(data, level)` |
| `barcode` | `code128` (default) | ASCII 0–127 | `code128.Encode` |
| `barcode` | `code39` | `0-9 A-Z - . $ / + %` and space (full ASCII with `full-ascii`) | `code39.Encode(data, checksum, fullASCII)` |
| `barcode` | `code93` | as `code39` | `code93.Encode(data, checksum, fullASCII)` |
| `barcode` | `ean8` | 7 digits, or 8 with a correct check digit | `ean.Encode` |
| `barcode` | `ean13` | 12 digits, or 13 with a correct check digit | `ean.Encode` |
| `barcode` | `codabar` | `0-9 - $ : / . +`, between start and stop characters `A`–`D` | `codabar.Encode` |
| `barcode` | `code25` | digits | `twooffive.Encode(data, false)` |
| `barcode` | `code25interleaved` | an even number of digits | `twooffive.Encode(data, true)` |

`code128` is the 1D default: it takes any ASCII text, where EAN takes only digits.

The two names do not overlap. A type of the other name is refused with `barcode.invalid` naming the right one (`[barcode,type=qr]`: "qr is a 2D code: use qrcode"); an unknown type is refused with `barcode.invalid` listing the types of the name. Data a type cannot encode (a letter in an EAN, a wrong check digit, an odd number of digits for `code25interleaved`, a QR text past its capacity) is refused with `barcode.invalid` naming the type and the reason. A refused code is shown as its data in a listing, with the warning.

### 2.3 Extensions and `--strict`

A `[qrcode]` block whose `type` is absent or `qr` is Asciidoctor Diagram's syntax: like `[mermaid]`, it is allowed in a strict run. Every other use is an extension of aldvs (`Since: 0.20.0`, `.specs/aldvs-extensions.md`): the `[barcode]` block, a `[qrcode]` block with another `type`, and both inline macros. A strict run on `.adoc` refuses them with `extension.forbidden`; `.adox` allows them; a document whose `:aldvs-min-version:` is older than 0.20.0 gets `extension.min-version`.

### 2.4 Attributes

Asciidoctor Diagram's, with its defaults, in CSS pixels (1px = 0.75pt) before any scaling:

| Attribute | Default | Meaning |
|---|---|---|
| `xdim` | `1` | Width of a module (the narrowest bar, or a square of a 2D code). |
| `ydim` | `xdim` | Height of a module of a 2D code. |
| `height` | `100` | Height of the bars of a 1D code. |
| `margin` | `10` | Quiet zone on every side. |
| `foreground` | `black` | Colour of the bars: `#rgb`, `#rrggbb` or a CSS colour name. |
| `background` | `white` | Colour of the quiet zone and the gaps; `transparent` draws none. |

aldvs adds, ignored by Asciidoctor Diagram:

| Attribute | Default | Meaning |
|---|---|---|
| `type` | `qr`, `code128` | The symbology (section 2.2). |
| `level` | `M` | QR error correction: `L`, `M`, `Q`, `H`. PDF417 security level `0`–`8` (default `2`). |
| `checksum` | off | `code39`, `code93`: add the check character. |
| `full-ascii` | off | `code39`, `code93`: full ASCII mode. |
| `text` | off | 1D codes: the data, in a monospace font, centred under the bars. |

`checksum`, `full-ascii` and `text` are on when given alone or with any value but `false`. `width` scales the whole code, quiet zone included, keeping its proportions; without them the code has its natural size from `xdim`, `ydim`, `height` and `margin`, shrunk to the column when wider (as an image). An invalid number, level or colour is reported with `barcode.attribute` and its default used; a number out of range is clamped (T-BC-01).

---

## 3. Drawing

`internal/barcode` turns (name, data, attributes) into an SVG document: a background `<rect>` unless `transparent`, one `<path>` with a rectangle per horizontal run of dark modules (merged along each row, so a QR code of version 10 is a few hundred rectangles, not thousands), and the `text` line when asked. `shape-rendering="crispEdges"`. Width and height are in px. Each renderer takes that SVG:

| Renderer | Block | Inline |
|---|---|---|
| `pdf` | Through the SVG path pictures and Mermaid diagrams already use (`builder.picture`): vector rectangles, no raster. A figure, tagged `<Figure>` with `/Alt` = `alt`, else the data. | The same picture, on the baseline as an inline image. |
| `html5`, `epub` | `<div class="imageblock barcode">` holding the inline `<svg role="img" aria-label="...">`, with the title as a caption; `width` becomes a CSS width when it is a number with a unit. An EPUB chapter with a code has the `svg` property in the manifest. | `<span class="image barcode">` holding the `<svg>`. |
| `docx` | The SVG with its bitmap fallback, through the path `docx/image.go` already has for SVG pictures. | As the block, inline. |
| `text` | The data, as a listing. | The data. |

Identical (name, data, attributes) are drawn once per document and reused (`barcode.Cache`).

---

## 4. Threat Model

### Assets and trust boundaries

- **Trusted:** aldvs, `boombuler/barcode` (through the module cache, `go.sum`-pinned, `govulncheck`-checked).
- **Untrusted:** the document: data, attributes, number of codes.
- **Downstream:** whoever scans the code. A code is opaque to a reader of the page: what it encodes is not visible.

### Threats and mitigations

| ID | Threat | Vector | Mitigation |
|---|---|---|---|
| **T-BC-01** | Resource exhaustion | Huge data, huge `xdim`/`height`/`margin`, thousands of codes. | Data at most 4 KiB per code (`barcode.limit`); `xdim`, `ydim` clamped to 0.1–100, `height` to 1–1,000, `margin` to 0–1,000; 2D codes at most 360,000 modules (600 × 600; the largest the library makes, a PDF417 of 4 KiB, is about 580 × 180) and 1D at most 10,000 modules; 256 distinct codes per document, refused ones included. Past a limit the data is shown, with a warning. |
| **T-BC-02** | Crash on hostile input | A library panic on data it did not expect. | Every encoder call runs under `recover`; a panic becomes `barcode.invalid`, never an aborted render. A fuzz target over every type (section 6). |
| **T-BC-03** | Markup injection in HTML, SVG or DOCX | Data or `alt` with `<`, `&`, `"`, `]]>`; a colour value such as `red" onload="...`. | The data never enters the SVG except through the XML escaper (`text` line, `aria-label`); colours are parsed to RGB and written as `#rrggbb`, never copied. |
| **T-BC-04** | Misleading code | A code that sends readers to a URL other than the text beside it suggests (quishing). | Out of aldvs's reach as a renderer; the manual tells authors to print the data next to the code (`text`, or a caption) and `alt` defaults to the data, so a screen reader and the PDF's tags expose it. |
| **T-BC-05** | Strict-mode bypass | An extension of section 2.3 in an `.adoc` under `--strict`. | Checked by the parser, block and inline, before any renderer runs. |
| **T-BC-06** | Supply chain | A compromised release of the library. | One small dependency, MIT, no transitive dependencies; pinned in `go.sum`; `make vuln` before each commit; its licence in `licenses/` and `NOTICE.md`. |

---

## 5. Architecture and Package Changes

| Package | Change |
|---|---|
| `go.mod` | `github.com/boombuler/barcode` v1.2.0. |
| `internal/barcode` | `Draw(name, data string, attrs map[string]string) (svg []byte, warnings []*Error, err error)`: types, validation, limits, encoding under `recover`, run merging, SVG. `Cache`: the per-document reuse and the 256-code limit. `IsBlock(name, style)` for the renderers. |
| `pkg/asciidoc/ast` | `Barcode`, an inline node: `Name`, `Data`, `Attributes`. |
| `pkg/asciidoc/inline` | `qrcode` and `barcode` as inline macros making a `Barcode`; `Options.Extension` reports their use to the block parser. |
| `pkg/asciidoc/ext` | `LookupCode`: the `Since` of the barcode extensions (0.20.0). |
| `pkg/asciidoc/parser` | Gating of section 2.3 for blocks and inline macros. |
| `pkg/asciidoc/asg` | `Barcode` omitted with `asg.omitted`, as an inline image. |
| `pkg/render/{pdf,html,epub,docx}` | Draw as in section 3 (`text` needs no change). |
| `docs/manual/aldvs.adoc` | Syntax, types, attributes, limits, the quishing advice; examples in the showcase. |
| `licenses/`, `NOTICE.md` | boombuler/barcode (MIT). |

---

## 6. Acceptance Criteria and Test Plan

Tests first (SDD rule 4).

1. **Encoding (`internal/barcode`):** each type draws a known input with the module count of the library; EAN check digits computed and verified; every invalid case of section 2.2 gives `barcode.invalid`, a type of the other name names the right one; the limits of T-BC-01 give `barcode.limit`; a third-party panic becomes `barcode.invalid`.
2. **SVG:** merged runs cover exactly the dark modules; `foreground`, `background`, `transparent`, `margin`, `xdim`, `ydim`, `height`, `text` change the SVG as specified; invalid attributes give `barcode.attribute` and the default; hostile data and colours are escaped or refused (T-BC-03).
3. **Syntax:** both block names on listing and literal blocks, and both inline macros, parse; `[barcode]`, `[qrcode,type=aztec]` and the inline macros under `--strict` give `extension.forbidden`, `[qrcode]` and `[qrcode,type=qr]` do not; `:aldvs-min-version: 0.19.0` gives `extension.min-version`; the inline fuzz target gets barcode seeds.
4. **PDF:** a QR code and an EAN-13 are drawn as vector paths (no image XObject); a titled code is a numbered figure; `width` scales it; an inline code sits in the line.
5. **Other renderers:** inline SVG with `role="img"` and `aria-label` in HTML and EPUB, and the `svg` manifest property; DOCX contains the SVG and its fallback; a code that cannot be drawn shows its data; titled codes are numbered with the images.
6. **Fuzzing and benchmarks (rule 9):** `FuzzDraw` over (name, type, data, attributes), 30 s per run in development; a benchmark of a version 40 QR code.
7. **Scanning (lab, rule 10, optional):** rasterise the showcase page and decode each code (`zbarimg` when installed, skipped otherwise).
8. **Coverage:** 80% or more on new and changed code.

---

## 7. Decisions (2026-12-17)

1. **Syntax:** two names, `qrcode` (2D) and `barcode` (1D), each with `type`; block (listing or literal) and inline macro only.
2. **Type defaults:** `qr` for `qrcode`, `code128` for `barcode`.
3. **Size defaults:** Asciidoctor Diagram's (`xdim=1`, `margin=10`, `height=100`): a short URL's QR code is about 1.2 cm wide; authors set `xdim` or `width`.
4. **Human-readable line:** off unless `text` is given.
5. **Extensions:** everything but a `[qrcode]` block of type `qr`, `Since: 0.20.0`.
