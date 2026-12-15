# Signature Areas Extension (`B-53`)

- **Status:** Implemented in 0.16.0
- **Backlog item:** `B-53` (`.specs/aldvs-backlog.md`)
- **Related specs:** `.specs/aldvs-extensions.md`, `.specs/aldvs-themes.md`, `.specs/aldvs-pdf.md`, `.specs/aldvs-rtl.md`
- **Module:** `github.com/dihedron/aldvs`

---

## 1. Goals

1. Provide a language extension that lets authors place **one or more signature areas** anywhere in a document (e.g., approval sheets, contracts, technical sign-offs, compliance certificates).
2. In PDF output, emit both a clean visual signature box (label, signer name, role, date/location lines) **and** a standards-compliant, unsigned interactive PDF signature field (`/FT /Sig` AcroForm Widget annotation, ISO 32000-1 §12.7.4.5) so recipients can cryptographically sign the document in-place with any compliant PDF signer (Adobe Acrobat, Okular, LibreOffice, macOS Preview, smartcards/eIDAS/PAdES tools, `pyHanko`, etc.).
3. Support ink-only (non-interactive) signature boxes when digital signing is not desired (`digital=false`).
4. Keep generated PDFs fully compliant with **PDF/A-3b** (ISO 19005-3) and **PDF/UA-1** (ISO 14289-1), verified by `veraPDF`.
5. Degrade gracefully in non-PDF renderers (`html5`, `docx`, `epub`, `text`) by rendering clean visual signature placeholders rather than dropping content.
6. Follow the extension framework (`.specs/aldvs-extensions.md`): gated by `--strict` on `.adoc`, allowed in `.adox`, and tracked by `:aldvs-min-version:`.

### Non-goals

- Applying cryptographic signatures inside `aldvs` itself (key management, HSM/PKCS#11, TSA timestamping, certificate chains). `aldvs` prepares valid empty signature fields for external signing tools.
- Embedding handwritten signature images inside the `/FT /Sig` signing widget (see Threat Model **T-SIG-04**).
- Arbitrary free-form coordinate placement on a page; signature areas flow naturally with document blocks so they never obscure document content.

---

## 2. Syntax (Extension Registration)

Because other AsciiDoc processors would render unknown block macros as literal text, this feature is registered in `pkg/asciidoc/ext` (`.specs/aldvs-extensions.md`):

| Kind | Name | `Since` | Purpose |
|---|---|---|---|
| Block macro | `signature` | `0.16.0` | Declares one signature area (`signature::[id][attrs]`). |
| Open block style | `signatures` | `0.16.0` | Groups multiple `signature::` macros into a multi-column grid (`[signatures]`). |

Both are refused with `extension.forbidden` under `--strict` on `.adoc` files, allowed on `.adox` files, and checked against `:aldvs-min-version:`.

### 2.1 Single signature macro

```asciidoc
signature::approver[label="Technical Approver", name="Andrea Funtò", role="Chief Architect", date=true]
```

Minimal form (auto-assigned field ID `signature-1`, `signature-2`, ...):

```asciidoc
signature::[label="Author"]
```

#### Target (`id`)

- Optional. When present, it becomes the PDF AcroForm signature field name (`/T`).
- Must match `^[a-zA-Z0-9_-]{1,64}$` (no dots `.`, which ISO 32000-1 interprets as partial field-name hierarchy separators, and no whitespace or control characters).
- Must be unique within the document; a duplicate explicit target is a fatal error (`signature.duplicate-id`).
- When omitted, `aldvs` assigns `signature-1`, `signature-2`, ... in document order, skipping any explicitly claimed names.

#### Attributes

| Attribute | Type | Default | Meaning |
|---|---|---|---|
| `label` | string | localized `"Signature"` | Heading/caption of the signature area (e.g., `"Approved by"`, `"Client"`). |
| `name` | string | `""` | Printed name of the expected signer. |
| `role` (alias `title`) | string | `""` | Signer role, job title, or organization. |
| `date` | bool or string | `false` | `true` prints a `Date: ________` line (localized); a non-boolean string prints a fixed date value; `false` omits it. |
| `location` | bool or string | `false` | `true` prints a `Place: ________` line (localized); a non-boolean string prints the literal location; `false` omits it. |
| `digital` | bool | `true` | In PDF output: `true` embeds an interactive `/FT /Sig` AcroForm widget; `false` renders a printable visual-only signature box. |
| `required` (or `%required`) | bool | `false` | Sets AcroForm field flag bit 2 (`Required`, `/Ff 2`) when `digital=true`. |
| `reason` | string | `""` | Human-readable purpose included in the widget's `/TU` accessible description (e.g., `"Approval for release"`). |
| `lock` | enum | `none` | `none` (default, allows subsequent co-signers) or `all` (emits `/Lock << /Type /SigFieldLock /Action /All >>`, locking the document after this field is signed — ISO 32000-1 Table 233). |
| `width` | length / `%` | `100%` (standalone) or grid column width | Box width (`50%`, `75mm`, `200pt`). |
| `height` | length | theme `pdf.block.signature.height` (`25mm`) | Height of the signing area (clamped to `8mm`–`150mm`). |
| `align` | `left`\|`center`\|`right` | `left` | Horizontal alignment when standalone `width < 100%`. |

Standard block theme overrides (`border-colour`, `border-width`, `border-style`, `background`, `radius`, `padding`, `colour`, `font`) and roles (`[.compact]`) are accepted as on any block (`.specs/aldvs-themes.md`).

### 2.2 Multiple signatures container (`[signatures]`)

Authors place two or more signatures side-by-side or in a multi-row grid using an open block with style `signatures`:

```asciidoc
[signatures,cols=2,gap=10mm]
--
signature::author[label="Prepared by", name="Alice Smith", role="Lead Engineer", date=true]
signature::reviewer[label="Reviewed by", name="Bob Jones", role="Security Officer", date=true]
signature::approver[label="Approved by", name="Carol Lee", role="VP Engineering", date=true, lock=all]
--
```

#### Container attributes

| Attribute | Type | Default | Meaning |
|---|---|---|---|
| `cols` | integer (`1`–`4`) | `min(count, 2)` | Number of signature columns per row. |
| `gap` | length | theme `pdf.block.signature.gap` (`8mm`) | Horizontal and vertical gap between signature boxes. |
| `title` (block title `.Sign-off`) | string | `""` | Optional caption/heading above the signature grid. |

Rules:
- Only `signature::` macros are expected inside `[signatures]`. Any other block emits a warning (`signature.unexpected-block`) and is ignored.
- An empty `[signatures]` block emits a warning (`signature.empty`) and produces nothing.
- Each row of signature boxes is atomic (`keep-together`): an individual signature box never splits across a page break. Multi-row grids may break cleanly between rows.
- In RTL documents (`B-23`), columns flow right-to-left and text inside each box aligns right.
- Multiple standalone `signature::` macros and multiple `[signatures]` blocks may appear anywhere in the same document; all interactive fields are collected into the single document-level `/AcroForm /Fields` array in reading order.

### 2.3 Signatures inside AsciiDoc table cells (`a|` cells)

Authors may also place `signature::` macros inside AsciiDoc table cells (column specifier `a`), for example in a document sign-off or revision-approval table:

```asciidoc
[cols="2,2,3",options="header"]
|===
| Role | Name | Signature

| Technical Reviewer
| Bob Jones
a| signature::reviewer[label="", height=18mm, date=true]

| Final Approver
| Carol Lee
a| signature::approver[label="", height=18mm, date=true, lock=all]
|===
```

Rules inside table cells:
- The signature box inherits the cell's inner content width unless `width` is specified explicitly (clamped to the cell width).
- In PDF output, the widget `/Rect` is computed from the cell's resolved shipout position on the final pass (accounting for page breaks across table rows and RTL column reversal).
- Setting `label=""` explicitly suppresses the label header line so the table column header can serve as the label without repetition.
- Repeating header rows (`[%header]`) MUST NOT contain `signature::` macros; if encountered inside a table header row, `aldvs` emits an error (`signature.in-header`) because a repeating header would duplicate the same `/T` field across pages.
- `[signatures]` containers inside table cells are not nested; emit `signature.unexpected-block` if placed inside a cell.

---

## 3. Visual Layout

Each signature box is rendered with a consistent internal structure:

```text
┌────────────────────────────────────────────┐
│ TECHNICAL APPROVER                         │  ← label (theme label-font / label-size)
│ ┌ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ┐ │
│ │                                        │ │  ← interactive /FT /Sig Rect (height)
│ │                                        │ │    (subtle dashed guide or clean box)
│ └ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ┘ │
│ Andrea Funtò                               │  ← name (if set)
│ Chief Architect                            │  ← role (if set)
│ Place: ____________   Date: ______________ │  ← location / date (if set)
└────────────────────────────────────────────┘
```

- When `digital=false`, a baseline signature rule is drawn across the bottom of the signing area instead of an interactive widget frame.
- Keeping `label`, `name`, `role`, `location`, and `date` **outside** the `/FT /Sig` widget rectangle ensures that when a digital signer stamps its visual signature appearance into the widget `/Rect`, the signer's printed identity and role remain clearly legible.

---

## 4. PDF Specification (ISO 32000-1, PDF/A-3b, PDF/UA-1)

### 4.1 AcroForm and Signature Widget Objects

When a document contains at least one `digital=true` signature area, `pkg/pdf` emits:

1. **One merged Field + Widget Annotation object per signature** (ISO 32000-1 §12.7.3.1, §12.7.4.5):
   ```pdf
   <<
     /Type /Annot
     /Subtype /Widget
     /FT /Sig
     /T (approver)
     /TU (Signature field: Technical Approver - Andrea Funtò)
     /Rect [x1 y1 x2 y2]
     /F 4
     /P <pageObjNum> 0 R
     /AP << /N <apFormXObjNum> 0 R >>
     /Ff 0
     /StructParent <parentKey>            % when PDF/UA is enabled
     /Lock << /Type /SigFieldLock /Action /All >>  % only when lock=all
   >>
   ```
   - **No `/V` entry:** the field is unsigned and ready for external signing.
   - **No `/A` or `/AA` entries:** `pkg/pdf/writer.go` must omit `/A` when `Annotation.Action == ""` (currently `writer.go:479` writes `"A": annot.Action` unconditionally and must be guarded).
   - **`/F 4`:** Print bit (bit 3) set; Hidden, Invisible, NoView, ToggleNoView all clear.
   - **`/P`:** indirect reference to the owning `/Page` object.
   - **`/T` and `/TU`:** encoded through `pkg/pdf`'s escaped PDF string serializer (UTF-16BE with BOM when non-ASCII; literal escaped ASCII otherwise).

2. **Normal appearance Form XObject (`/AP << /N ... >>`):**
   - Required by PDF/A-3b (§6.3.3) for every visible annotation with non-zero area.
   - Valid Form XObject: `/Type /XObject /Subtype /Form /BBox [0 0 w h] /Resources << >>`, with an empty content stream (the visible dashed border / frame is already drawn on the page content stream beneath the widget, so the empty appearance neither obscures the guide nor triggers `/NeedAppearances`).
   - Replaced automatically by external PDF signers when they sign the field.

3. **Document Catalog `/AcroForm`:**
   ```pdf
   /AcroForm <<
     /Fields [ <sig1> 0 R <sig2> 0 R ... ]
     /SigFlags 0
   >>
   ```
   - `/Fields` lists all signature widget object references in deterministic reading order.
   - `/NeedAppearances` is **never** emitted (forbidden by PDF/A-3b §6.4.1).
   - `/SigFlags` is `0` (or omitted): bit 1 (`SignaturesExist`) must NOT be set on an unsigned PDF; signers set `/SigFlags 3` upon applying the first signature.

4. **Multi-pass shipout safety:**
   - `aldvs` may run multiple layout passes (ToC, LoF, LoT). Signature widget coordinates and `/AcroForm` registration happen only on the **final** shipout pass, using final page object numbers and post-layout coordinates (including RTL mirroring).

### 4.2 PDF/A-3b and PDF/UA-1 Conformance

- **PDF/A-3b (ISO 19005-3):**
  - Every widget carries `/F 4` and `/AP << /N ... >>`.
  - No `/NeedAppearances`, no `/AA`, no JavaScript `/A`, no transparency issues.
- **PDF/UA-1 (ISO 14289-1 §7.18):**
  - Each widget has a non-empty `/TU` description (combining `label`, `name`, `role`, and `reason`).
  - The structure tree wraps each widget in a `<Form>` structure element referencing the widget via an `OBJR` dictionary (`<< /Type /OBJR /Obj <widgetRef> /Pg <pageRef> >>`).
  - Each widget carries `/StructParent <k>` mapped in `/StructTreeRoot /ParentTree`.
  - Pages containing annotations emit `/Tabs /S`.
  - Verified in CI with `veraPDF` against both `pdfa=3b` and `pdfua=1`.

---

## 5. Non-PDF Renderers

| Renderer | Output |
|---|---|
| `html5` | `<div class="signatures" style="--sig-cols: N">` wrapping `<figure class="signature-box">` elements with CSS grid layout, dashed box, label, name, role, date/location lines. Pure HTML+CSS, no JavaScript. |
| `epub` | Same semantic HTML+CSS structure as `html5`, styled cleanly for e-readers. |
| `docx` | Borderless layout table with `cols` columns (for `[signatures]`) or single cell (standalone), each containing a framed box and metadata paragraphs. |
| `text` | Plain text lines (`[Signature: <label> — <name> (<role>)]`). |

If a document sets `digital=true` and renders to a non-PDF format, no error is raised (visual signature area is rendered cleanly; optionally emit an info diagnostic `signature.non-pdf-visual-only` under `-v`).

---

## 6. Theme Keys and Locales

### Theme (`pkg/theme`, `.specs/aldvs-themes.md`)

New section `pdf.block.signature` (inherits from `pdf.block` and `pdf.text`):

```yaml
pdf:
  block:
    signature:
      height: 25mm
      gap: 8mm
      padding: 6pt
      radius: 2pt
      border-colour: default-border-colour
      border-width: 0.5pt
      border-style: solid
      background: "#ffffff"
      area-border-colour: default-border-colour
      area-border-width: 0.5pt
      area-border-style: dashed
      label-font: default-sans-font
      label-size: 9pt
      label-colour: default-heading-colour
      meta-size: 9pt
      meta-colour: default-muted-colour
      rule-colour: default-rule-colour
      rule-width: 0.5pt
```

### Locales (`pkg/locale`)

New optional label keys (with English defaults in `en.yaml` and fallback for other locales):

| Key | Default (`en`) |
|---|---|
| `signature.label` | `Signature` |
| `signature.date` | `Date` |
| `signature.location` | `Place` |

---

## 7. Threat Model

### Assets and Trust Boundaries

- **Trusted:** `aldvs` parser, layout engine, PDF writer, built-in theme defaults.
- **Untrusted:** `.adoc` / `.adox` document content (macro target IDs, attributes, labels, repetition counts, dimensions).
- **Downstream consumers:** PDF viewers and cryptographic PDF signing tools that parse `/AcroForm` and `/FT /Sig` widgets.

### Threats and Mitigations

| ID | Threat | Attack Vector | Mitigation |
|---|---|---|---|
| **T-SIG-01** | PDF dictionary / action injection | Malicious target or attribute text (`a) /AA << /O ... >> (`) breaks out of PDF string literal to inject `/AA`, `/JavaScript`, or `/URI` into the widget annotation. | Validate `/T` strictly against `^[a-zA-Z0-9_-]{1,64}$`. Serialize `/T` and `/TU` solely through `pkg/pdf`'s escaped PDF string encoder (UTF-16BE with BOM for non-ASCII). Never emit `/A` or `/AA` on signature widgets. Guard `writer.go` so empty `Annotation.Action` omits `/A`. |
| **T-SIG-02** | Resource exhaustion / annotation bomb | Document includes thousands of `signature::[]` macros or extreme `height`/`cols`/`label` values to exhaust memory or stall PDF viewers. | Cap signature fields per document at `64` (`signature.limit` error beyond cap). Clamp `cols` to `1..4`, `height` to `8mm..150mm`, `width` to page content width, and attribute strings to `256` runes. |
| **T-SIG-03** | Visual clickjacking / hidden signature field | Signature widget overlaps legal text or has zero area (`[0 0 0 0]`) so a signer inadvertently signs unseen content or hidden fields. | Flow signature boxes strictly as normal unsplittable document blocks (no arbitrary absolute positioning, no floats). Enforce minimum visible widget dimensions (`>= 20mm x 8mm` when `digital=true`). A `digital=true` area with less than 20mm of width (a narrow table column) fails with `signature.too-narrow` instead of losing its field; `digital=false` has no field and is accepted at any width. Always emit `/F 4` (visible + printable; never Hidden/Invisible/NoView). |
| **T-SIG-04** | Spoofed "already signed" visual appearance | Untrusted document places fake signed stamp graphics inside the signing widget or tricks viewers into showing a signed state. | `signature::` does not accept images inside the `/FT /Sig` widget; `/AP /N` is always an empty Form XObject generated by `aldvs`. Unsigned PDFs never set `/V` or `/SigFlags 1` (`SignaturesExist`). |
| **T-SIG-05** | Strict-mode extension bypass | Untrusted `.adoc` uses `signature::` or `[signatures]` under `--strict`. | Registered in `pkg/asciidoc/ext`; parser rejects with `extension.forbidden` before any renderer runs. |
| **T-SIG-06** | Duplicate AcroForm field name corruption | Two `signature::approver[]` macros produce conflicting `/T` entries, causing signers to attach signatures to the wrong page or reject the file. | Track all field IDs per document; duplicate explicit IDs fail compilation with `signature.duplicate-id`. |
| **T-SIG-07** | PDF/A-3b / PDF/UA-1 compliance failure | Missing `/AP /N`, `/NeedAppearances true`, missing `/TU`, or untagged widget breaks archival/accessibility validation. | Emit compliant `/AP /N`, `/F 4`, `/P`, `/TU`, `<Form>`+`OBJR`+`/StructParent`+`/ParentTree`, `/Tabs /S`; enforce with `veraPDF` CI test. |

---

## 8. Architecture and Package Changes

| Package | Change |
|---|---|
| `pkg/asciidoc/ext` | Register block macro `"signature"` and block style `"signatures"` (`Since: "0.16.0"`). |
| `pkg/asciidoc/ast` | Represent `[signatures]` as an open block with style `"signatures"` (or dedicated node if cleaner) containing `ast.Macro{Name: "signature", Extension: true}` children. |
| `pkg/asciidoc/parser` | Enforce `--strict` / `:aldvs-min-version:` automatically via existing `ext` hooks; validate `[signatures]` child rules. |
| `pkg/pdf` | Guard `writer.go` so empty `Annotation.Action` omits `/A`; add `SignatureField` / `AddSignatureWidget(page, rect, opts)` API emitting `/FT /Sig` widget, empty `/AP /N` Form XObject, `/P`, `/TU`, `/Lock`, and catalog `/AcroForm << /Fields [...] /SigFlags 0 >>`; wire `/StructParent` and `OBJR` for PDF/UA. |
| `pkg/typeset/document` & `pkg/typeset/flow` | Support a block callback / deferred widget hook executed at final page shipout with resolved page & bounding rectangle (analogous to link annotations). |
| `pkg/theme` & `pkg/theme/builtin/default` | Add `pdf.block.signature` defaults and theme validation keys. |
| `pkg/locale` | Add `signature.label`, `signature.date`, `signature.location` labels. |
| `pkg/render/pdf` | Render standalone `signature::` and `[signatures]` grid, emit PDF widgets on final pass, enforce limits (`maxSignatures = 64`, duplicate ID check). |
| `pkg/render/{html,epub,docx,text}` | Render visual signature boxes and grids. |
| `docs/` | Update `docs/manual/aldvs.adoc` (Extensions chapter + Themes reference) and showcase example. |

---

## 9. Acceptance Criteria and Test Plan

1. **Parser & extension gating (`pkg/asciidoc/parser`, `pkg/asciidoc/ext`):**
   - `signature::approver[...]` and `[signatures]` parse as extension nodes; `--strict` rejects both in `.adoc` with `extension.forbidden` and allows them in `.adox`.
   - `:aldvs-min-version:` warns when lower than `0.16.0`.
   - Fuzz target `FuzzParse` includes `signature::` and `[signatures]` seeds.
2. **PDF AcroForm & structure (`pkg/pdf`, `pkg/render/pdf`):**
   - Single `signature::` emits valid `/AcroForm /Fields` with 1 `/FT /Sig` widget, `/F 4`, `/P`, `/AP /N`, `/TU`, no `/V`, no `/A`, no `/AA`, no `/NeedAppearances`.
   - `[signatures,cols=2]` with 3 signatures emits 3 distinct widgets in reading order, positioned in a 2-column grid (2 on row 1, 1 on row 2) with non-overlapping `/Rect` coordinates.
   - `digital=false` emits visual signature box with zero `/AcroForm` or `/Widget` annotations.
   - `lock=all` emits `/Lock << /Type /SigFieldLock /Action /All >>`; `required=true` sets `/Ff 2`.
   - Duplicate explicit ID returns `signature.duplicate-id`; invalid ID (e.g., containing `.` or `)` or injection payload) is rejected; `> 64` signatures returns `signature.limit`.
   - Multi-pass document (with `:toc:` + `signature::`) emits widgets only once on the final page number (no duplicate widgets from pass 1).
   - Table-cell `signature::` inside `a|` cells renders inside the cell bounds with accurate final-pass `/Rect` coordinates (including multi-page tables); `signature::` inside a repeating table header fails with `signature.in-header`.
   - RTL document mirrors column order and widget rectangles accurately.
   - PDF/A-3b (`pdfa=3b`) and PDF/UA-1 (`pdfua=1`) outputs pass `veraPDF` validation (in `pkg/render/pdf/verapdf_test.go`).
3. **Non-PDF renderers (`pkg/render/{html,epub,docx,text}`):**
   - Render standalone `signature::`, `[signatures]` grids, and table-cell `signature::` with label, name, role, date/location, and escape all HTML/XML characters safely.
4. **Coverage & hygiene:**
   - `>= 80%` statement coverage on all new/modified code, `go test -race ./...`, `golangci-lint`, `govulncheck`.
