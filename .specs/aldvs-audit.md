# aldvs: second audit and remediation plan

Status: approved by owner (2026-12-13). Covers the repository audit of `cmd/`, `internal/`, `pkg/` (excluding the HarfBuzz port `pkg/text/textshape` and generated Unicode tables, scheduled for Phase 2 below).

## Scope and threat model

`aldvs` is both a single-user CLI tool and a Go library that promises safe handling of untrusted AsciiDoc documents, images, and theme packs (`.specs/aldvs_specification.md`, `README.md`). Assumed loads:

1. **Untrusted CLI input:** hostile `.adoc` files, SVGs, PNGs, imported PDFs, math formulas, or `.zip`/directory theme packs supplied by third parties.
2. **Concurrent library service:** a Go program parsing a document once and rendering it across goroutines into one or more formats.

Primary threats addressed by these findings:
- **T-XSS / Script injection:** attacker-controlled HTML/EPUB markup or remote `<script>` execution (`AUD-01`, `AUD-02`).
- **T-OOM / DoS:** unbounded memory amplification, decompression bombs, infinite loops, stack overflows, and quadratic CPU paths (`AUD-04`, `AUD-05`, `AUD-06`, `AUD-12`).
- **T-FS / Local file disclosure:** symlink escapes and path traversal in theme packs (`AUD-04`).
- **T-Crash / Availability:** runtime panics on valid or crafted inputs, and persistent output lockouts after `SIGINT`/crash (`AUD-03`, `AUD-07`, `AUD-14`, `AUD-15`).
- **T-Race / Integrity:** unsynchronized mutations of caller ASTs and package globals under concurrent library use, plus PDF/XMP injection and PDF/A CMap violations (`AUD-08`, `AUD-09`).

---

## Tracking table

| ID | Priority | Branch | Summary | Status |
| :--- | :--- | :--- | :--- | :--- |
| `AUD-01` | Must fix | `fix-aud-01-html-epub-xss` | Escape section/image roles and filter all HTML/EPUB URLs | open |
| `AUD-02` | Must fix | `fix-aud-02-html-remote-scripts` | Gate document-supplied remote `<script>` URLs in HTML5 | open |
| `AUD-03` | Must fix | `fix-aud-03-parser-panics` | Fix inline attribute-expansion slice panic and table `rowspan >= 3` panic | open |
| `AUD-04` | Must fix | `fix-aud-04-theme-pack-security` | Harden theme packs against zip bombs, `uint64` overflow, symlinks, and `..` | open |
| `AUD-05` | Must fix | `fix-aud-05-memory-bombs` | Cap memory expansion in preprocessor, PNG zlib inflate, and `mathtex` macros | open |
| `AUD-06` | Must fix | `fix-aud-06-svg-pdf-math-dos` | Fix infinite loops, overflows, and recursion-depth bypasses in SVG/PDF/math | open |
| `AUD-07` | Must fix | `fix-aud-07-staging-and-signals` | Prevent Ctrl+C/crash `.aldvs-partial` lockouts and staging collisions | open |
| `AUD-08` | Must fix | `fix-aud-08-concurrency-races` | Eliminate data races in `StyleXrefs`, `csscolors`, `theme.Show`, and `bag.Logger` | open |
| `AUD-09` | Must fix | `fix-aud-09-pdf-escaping-and-cmap` | Escape PDF `/Lang`, font names, XMP XML attributes, and chunk `ToUnicode` CMap | open |
| `AUD-10` | Must fix | `fix-aud-10-dropcap-and-nocolor` | Fix `drop-cap.colour` YAML tag and `theme show --no-color` flag | open |
| `AUD-11` | Must fix | `fix-aud-11-locale-en-and-dot-assets` | Fix `en-GB`/`en-US` locale lookup and `./` relative asset paths | done |
| `AUD-12` | Must fix | `fix-aud-12-quadratic-cpu` | Fix `O(n^2)` loops in `inline.tryQuote`, `hyphenation`, and `parser.freshID` | open |
| `AUD-13` | Must fix | `fix-aud-13-release-major-awk` | Fix `make release-major` version bump in `release.mk` | open |
| `AUD-14` | Should fix | `fix-aud-14-fuzz-panic-check` | Fail `FuzzParse` on `parser.panic` diagnostics | open |
| `AUD-15` | Should fix | `fix-aud-15-common-docx-epub-tests` | Fix `common` double-walk, `docx/omml` panic, EPUB zip duplicates; add tests | open |
| `AUD-16` | Should fix | `fix-aud-16-fd-leaks` | Close image/pattern/output file handles on completion and error paths | open |
| `AUD-17` | Should fix | `fix-aud-17-pdf-caching` | Cache Mermaid fonts/SVGs across passes and running images across pages | open |
| `AUD-18` | Should fix | `fix-aud-18-dead-code-cleanup` | Remove dead code in `internal/pdfdisassembler` and HTML import silencers | open |
| `AUD-19` | Should fix | `fix-aud-19-html-docx-dedup` | Deduplicate theme, math, and document helpers between HTML and DOCX | open |
| `AUD-20` | Nice to have | `fix-aud-20-alloc-cleanups` | Store DOCX ZIP parts as `[]byte` and hoist per-token math replacers/maps | open |

---

## Detailed findings and acceptance criteria

### Must fix

#### AUD-01 — HTML and EPUB allow script injection through unescaped roles and URLs
- **Locations:** `pkg/render/html/body.go:142`, `pkg/render/html/image.go:72-93,125`, `pkg/render/html/inline.go:133-163,182,204`, `pkg/render/html/body.go:338`
- **Problem:** Section `<div>` and inline image `<span>` concatenate user `role` values directly into `class="..."` without escaping (`[role='x"><script>alert(1)</script>']`). `xref:javascript:alert(1)//.adoc[click]`, failed `:data-uri:` image fallbacks, `:iconsdir:`, and video `poster` bypass `d.url` scheme filtering.
- **Fix:** Escape `class` attributes via `attrList`/`esc` on `body.go:142` and `image.go:125`. Route `docLink`, `dataURI` fallbacks, icon `src`, and video `poster` through `d.url`.
- **Acceptance criteria:**
  - Tests assert that section roles and inline image roles with quotes/angle brackets are HTML-escaped in both HTML5 and EPUB output.
  - Tests assert that `xref:javascript:...`, `image::javascript:...[]` (with and without `:data-uri:`), `:iconsdir: javascript:...`, and `video::v.mp4[poster="javascript:..."]` are blocked by `d.url`.

#### AUD-02 — Untrusted AsciiDoc can load arbitrary remote JavaScript in HTML5
- **Locations:** `pkg/render/html/highlight.go:118-143`, `pkg/render/html/page.go:208-217`
- **Problem:** Under default renderer options, document attributes `:highlightjsdir:`, `:prettifydir:`, and `:mathjax-url:` cause the renderer to emit `<script src="https://evil.example/...">`.
- **Fix:** Do not allow document attributes to inject arbitrary remote `<script>` URLs by default. Add an explicit renderer option (or gate remote script URLs behind an opt-in option, documented in `aldvs renderer show html5` and `.specs/aldvs-html.md`), defaulting to safe behaviour (built-in highlighting or refusing untrusted remote script origins).
- **Acceptance criteria:**
  - Under default options, `:source-highlighter: highlight.js` + `:highlightjsdir: https://evil.example` and `:stem: latexmath` + `:mathjax-url: https://evil.example/x.js` emit no `<script src="https://evil.example...">` tag and record a diagnostic warning.
  - Opt-in behaviour (if provided) works when explicitly enabled by the caller, and docs/spec match.

#### AUD-03 — Parser crashes on attribute-expanded URLs and tall table spans
- **Locations:** `pkg/asciidoc/inline/macros.go:151-162,374-392,433`, `pkg/asciidoc/parser/tables.go:381,475-485`
- **Problem:**
  1. `:x: https` + `{x}://a.b` computes `start := i - len(n)` as `-2` and slices `s[-2:k]`; `:u: aaaa` + CSV `,===\n{u}@b.co\n,===` calls `c.pos(-1)` and panics in `tables.go:381`.
  2. A table cell with `rowspan >= 3` covering all columns (`|===\n.3+|a\n|b\n|===`) hits `if col >= n` once instead of looping, then indexes `cols[n]`.
- **Fix:** Only trim/match literal unexpanded names in `trimName`/`email` (or clamp `start` and construct targets safely without negative slicing); clamp `off` in `tables.go:381`; change `if col >= n` at `tables.go:476` to `for col >= n`.
- **Acceptance criteria:**
  - Regression tests for `{x}://a.b` (`:x: https`), `ht{x}://a.b` (`:x: tps`), CSV `{u}@b.co` (`:u: aaaa`), and `|===\n.3+|a\n|b\n|===` pass with zero `parser.panic` diagnostics and valid ASTs.

#### AUD-04 — Theme packs allow zip bombs and symlink escapes
- **Locations:** `pkg/theme/pack.go:37-49,56-67,95-138`, `pkg/theme/resolve.go:222`, `pkg/theme/write.go:26-38,61,86`, `pkg/theme/check.go:80,97,113,129`, `pkg/render/pdf/images.go:70-76`
- **Problem:** `openZip` sums untrusted `UncompressedSize64` (can overflow `uint64` or be spoofed) and later reads use unbounded `fs.ReadFile`. Directory packs use `os.DirFS`, which follows symlinks outside the pack directory and enforces no size/count limits. `check.go:113` allows `..` image refs that escape `images/` (e.g. `../theme.yaml`).
- **Fix:** Read zip archives via `os.Open` + `io.LimitReader(f, maxPackBytes+1)`; check `f.UncompressedSize64 > uint64(maxPackBytes)-total` before adding; route all entry reads through a bounded reader enforcing per-file and cumulative `maxPackBytes` limits; open directory packs with `os.OpenRoot` (rejecting symlinks and enforcing file/byte limits); reject `..` / non-`images/` paths in `check.go:113` and check `fs.ReadFile` errors at `check.go:129`.
- **Acceptance criteria:**
  - Tests cover spoofed/bomb zip entries, `uint64` overflow header rejection, symlink escape inside directory packs, and `../theme.yaml` image ref rejection in `Catalog.Check`.

#### AUD-05 — Small untrusted inputs can exhaust RAM in preprocessor, PNG, and math parsers
- **Locations:** `internal/preprocessor/preprocessor.go:444-452,541-543,639-666`, `pkg/pdf/pngdec.go:302`, `pkg/render/pdf/mathtex/lex.go:189-194,299-321`
- **Problem:** Unbounded `preprocessor.expand` on `ifeval`/`include`, `reindent` (`indent=1000`) padding before `MaxLines`/`MaxTotalBytes`, unbounded `io.ReadAll(zipReader)` on RGBA/GrayA PNGs, and single-step `mathtex.substitute` expanding before checking `maxExpanded`.
- **Fix:** Bound `preprocessor.expand` output size; enforce remaining `MaxLines`/`MaxTotalBytes` inside `reindent` (or apply indent lazily); bound PNG zlib inflate with `io.LimitReader(zipReader, expected+1)` where `expected = int64(1+pixelBytes*w)*int64(h)`; pass remaining budget `maxExpanded - s.produced` into `mathtex.substitute` and abort early when exceeded.
- **Acceptance criteria:**
  - Unit tests verify that each of the four bomb patterns fails cleanly with a bounded error and small memory footprint.

#### AUD-06 — Crafted SVG, imported PDF, and math inputs can hang or crash the process
- **Locations:** `pkg/svgreader/raster.go:23-31,302-369`, `pkg/svgreader/svg.go:352-357`, `pkg/svgreader/gradient.go:128-159`, `internal/pdfdisassembler/xref.go:312-371`, `internal/gofpdi/writer.go:300-350`, `pkg/render/pdf/mathtex/parse.go:111-173`, `pkg/render/pdf/mathtex/chem.go:169-234`, `pkg/render/pdf/asciimath/asciimath.go:67,240-308`
- **Problem:** `svgreader.dashed` spins forever on tiny dashes (`1e-9`) and misses `IsInf`; `Rasterize` `w*h` overflows `int`; nested `<defs>`/`<linearGradient>` bypass `MaxDepth`/`MaxElements`; `pdfdisassembler` `/W` overflows `rowSize` and panics on slice bounds; `gofpdi.writeResources` recurses infinitely on cyclic `/Resources`; braceless `mathtex`/`\ce` and `asciimath` (`ul ul ...`, `frac frac ...`) bypass `maxDepth` (and `asciimath` `bb sf x` emits duplicate `mathvariant` XML attributes).
- **Fix:** Cap dash iterations, reject non-finite values, check `w > MaxRasterPixels/h`, enforce depth/count in `<defs>`/gradients; bound `/W[i] <= 8` in `xref.go`; cycle-check indirect references in `gofpdi.writeResources`; guard recursion in `mathtex` (`atom`/`formula`) and `asciimath.simple`, and deduplicate attributes in `asciimath.node.with`.
- **Acceptance criteria:**
  - Unit tests cover each hostile input without hanging, panicking, or exceeding depth/memory bounds, plus valid `bb sf x` producing well-formed MathML.

#### AUD-07 — Pressing Ctrl+C permanently locks out future compiles to the same output file
- **Locations:** `internal/cli/ui/ui.go:206-211`, `pkg/render/host.go:97`, `internal/command/document/document.go:361`
- **Problem:** `UI.run` calls `os.Exit(130)` on `SIGINT`/`SIGTERM`, bypassing `defer host.Close()`/`host.Abort()` and leaving `<name>.aldvs-partial` on disk. `DirHost.Create` opens `<name>.aldvs-partial` with `O_EXCL`, causing all subsequent compiles (and concurrent runs) to fail with "file exists".
- **Fix:** Generate a unique staging filename per `Create` call (e.g. random hex suffix inside `h.out` with `O_EXCL`, recording the staging name on `stagedFile`), and wire signal handling via `signal.NotifyContext` in `document.go` so `UI` restores the cursor and `defer host.Close()` cleans up staged files cleanly.
- **Acceptance criteria:**
  - Tests verify two concurrent `DirHost` instances writing to the same destination filename do not collide, a pre-existing stale `.aldvs-partial` file does not block `Create`, and cancellation cleans up staged files.

#### AUD-08 — Concurrent library rendering has data races on shared AST, global colors, and themes
- **Locations:** `pkg/asciidoc/resolve/xrefstyle.go:105`, `pkg/render/{pdf,html,docx}`, `pkg/typeset/frontend/color.go:41,287-294`, `pkg/theme/show.go:37-46`, `pkg/typeset/bag/core.go:23,32-35`, `pkg/pdf/writer.go:23`
- **Problem:** `StyleXrefs` mutates `ast.Xref.Content` in place; `parseColor` mutates `SpotcolorID` on shared pointers from global `csscolors`; `theme.Resolved.Show` mutates shared `yaml.Node.Content`; `bag.SetLogger` writes unsynchronized globals.
- **Fix:** Change `StyleXrefs` to return `map[*ast.Xref]string` (no AST mutation) and update PDF/HTML/DOCX renderers to look up styled text from that map; copy `*col` in `parseColor` and track defined colors in a separate map; clone `n.Content` in `theme.setFlow`; guard global fallback logger with `atomic.Pointer[slog.Logger]`.
- **Acceptance criteria:**
  - Concurrent `-race` tests pass for: parallel `pdf`/`html`/`docx` renders of a shared `*ast.Document` with `:xrefstyle: short`, parallel `frontend.GetColor("pantone black")`, parallel `theme.Resolved.Show`, and parallel `bag.SetLogger`.

#### AUD-09 — PDF output allows dictionary/XML injection and violates the 100-entry `ToUnicode` CMap limit
- **Locations:** `pkg/typeset/document/document.go:3005,3876`, `pkg/pdf/pdffont.go:338-347,470-488`, `pkg/pdf/writer.go:24`, `pkg/typeset/document/xmlwriter.go:32,50,62`
- **Problem:** `/Lang` strings are emitted via `fmt.Sprintf("(%s)", ...)` without PDF string escaping; XMP attributes use `%q` instead of XML escaping; `fontNamePDF` bypasses full ISO 32000-1 §7.3.5 name escaping; `ToUnicode` emits all glyphs in one `beginbfchar` block (>100 violates Adobe TN #5411 / PDF/A / PDF/UA).
- **Fix:** Use `pdf.String` for `/Lang`; escape XML attributes with `xmlEscape` in `xmlwriter.go`; escape all non-regular/delimiter bytes in `pdf.Name`/`fontNamePDF`; emit `beginbfchar` in chunks of at most 100 entries.
- **Acceptance criteria:**
  - Tests verify `/Lang` with `)`/`\`, XMP attributes with `"`/`&`/`<`, font names with delimiters, and a `ToUnicode` CMap with 250 glyphs splits into blocks of 100, 100, and 50.

#### AUD-10 — Theme `drop-cap.colour` cannot be set, and `--no-color` flag fails
- **Locations:** `pkg/render/pdf/theme.go:249`, `pkg/render/pdf/themeload.go:333`, `internal/command/theme/show.go:16`
- **Problem:** `themeload.spelled` normalizes `colour` to `color`, so `DropCap.Color`'s `yaml:"colour"` tag can never match. `theme show` uses `alias:"no-color"` on an option field, which `go-flags` ignores.
- **Fix:** Change `theme.go:249` to `` `yaml:"color"` ``; add a real `NoColor` flag (`long:"no-color"`) in `show.go` and combine `c.NoColour || c.NoColor`.
- **Acceptance criteria:**
  - Tests verify both `drop-cap.color` and `drop-cap.colour` load cleanly in PDF themes, and both `aldvs theme show --no-colour` and `--no-color` succeed.

#### AUD-11 — Regional English tags (`en-GB`, `en-US`) return a false error, and `./` asset paths fail
- **Locations:** `pkg/locale/catalog.go:116-124`, `pkg/render/host.go:60-74`, `pkg/render/html/image.go:25-48`, `pkg/render/docx/image.go:37-44`, `pkg/render/epub/epub.go:177-181`
- **Problem:** `Catalog.Labels("en-GB")` matches `"en"` when `norm != "en"` and returns `NotFoundError`. `image::./pic.png[]` passes `"./pic.png"` uncleaned to `DirHost.Asset`, failing `fs.ValidPath`.
- **Fix:** Track the base chain length in `Catalog.Labels` so matching `"en"` inside `chain(norm)` (such as `en-GB` -> `["en-GB", "en"]`) sets `found = true`; clean relative asset paths with `path.Clean` in `DirHost.Asset` (when `!path.IsAbs(ref)` and before `validName`) or callers.
- **Acceptance criteria:**
  - Tests verify `Catalog.Labels("en-GB")` and `Catalog.Labels("en-US")` return nil error while `Catalog.Labels("xx-YY")` still returns `*NotFoundError`.
  - Tests verify `DirHost.Asset(ctx, "./logo.svg")` succeeds while `../secret.txt` stays rejected.

#### AUD-12 — Quadratic CPU slowdowns on repeated markup, long tokens, and duplicate headings
- **Locations:** `pkg/asciidoc/inline/inline.go:394-408`, `pkg/text/hyphenation/hyphenation.go:122-136`, `pkg/asciidoc/parser/parser.go:546-550`
- **Problem:** `inline.tryQuote` rescans all remaining characters with `runOf` on every pair without charging `sc.budget`; `hyphenation.Hyphenate` checks all `O(n^2)` substrings of arbitrarily long tokens; `parser.freshID` probes `_id_2.._id_k` from `2` on every duplicate heading.
- **Fix:** Check `i+1 < hi && s[i+1] == c` for unconstrained quotes and only call `runOf` when skipping an unmatched run; record `maxPatternLen` (runes) in `hyphenation.New` and bound the inner loop; store `idCount map[string]int` on `parser`.
- **Acceptance criteria:**
  - Benchmarks/tests confirm linear-time completion on 200 KB of `*`, a 20k-rune unbroken token in `Hyphenate`, and 5,000 duplicate headings.

#### AUD-13 — `make release-major` tags `v1.0.0` instead of bumping the major version
- **Locations:** `release.mk:9`
- **Problem:** `awk` coerces `"v1"` to `0` before adding `1`, producing `v1.0.0` for any `vN.Y.Z`.
- **Fix:** Strip leading `v` in `awk` (`sub(/^v/, "", $1)`) before incrementing `$1`.
- **Acceptance criteria:**
  - Verified shell check on `v0.13.2` -> `v1.0.0`, `v1.2.3` -> `v2.0.0`, `v2.9.0` -> `v3.0.0`.

---

### Should fix

#### AUD-14 — Parser fuzz test silently ignores panics
- **Locations:** `pkg/asciidoc/parser/fuzz_test.go:21`
- **Problem:** `FuzzParse` discards `diags`, hiding `parser.panic` diagnostics caught by `recover()`.
- **Fix:** Inspect `diags` and fail the fuzz test if any diagnostic has `Code == "parser.panic"`.
- **Acceptance criteria:**
  - `FuzzParse` fails if a panic diagnostic is emitted; all existing seeds plus `AUD-03` regression seeds pass.

#### AUD-15 — Risky shared helpers and DOCX/EPUB renderers lack direct tests
- **Locations:** `pkg/render/common/common.go:44-63`, `pkg/render/docx/omml.go:196-211`, `pkg/render/epub/epub.go:177-213`, `pkg/render/epub/pack.go:35-38,108-115`, `pkg/asciidoc/ext/ext.go`
- **Problem:** `pkg/render/common` has zero unit tests (hiding double-walk of unnumbered level-1 appendices); `docx` and `epub` skip `rendertest.Run` (hiding `omml.nary` slice panic and EPUB duplicate ZIP entry / `META-INF/` path bugs); `pkg/asciidoc/ext` has no tests.
- **Fix:** Fix the double-walk in `common.go`, guard `len(n.kids)` in `omml.go`, use an image-only media-type table and collision/path validation in `epub`, and add unit tests for `common`, `ext`, and `rendertest.Run` conformance tests for `docx` and `epub`.
- **Acceptance criteria:**
  - `go test -race ./pkg/render/common ./pkg/render/docx ./pkg/render/epub ./pkg/asciidoc/ext` passes with >=80% coverage on touched/new code.

#### AUD-16 — Open file descriptors leak on loaded images and error paths
- **Locations:** `pkg/pdf/imagefile.go:95-108`, `pkg/text/lang/lang.go:27-37`, `pkg/pdf/writer.go:724-732`, `pkg/typeset/frontend/frontend.go:142-157`
- **Problem:** `LoadImageFileWithBox` opens an `*os.File` that is never closed; `LoadPatternFile`, `FinishAndClose`, and `frontend.Finish` leak open handles on early error returns.
- **Fix:** Track ownership (`ownsReader bool`) on `Imagefile` and close `imgf.r` in `finish()` (and immediately after `parsePNG()`); ensure `Close()` runs via `defer` or error-safe cleanup in `LoadPatternFile`, `FinishAndClose`, and `frontend.Finish`.
- **Acceptance criteria:**
  - Tests verify file handles are closed on both success and error paths.

#### AUD-17 — Mermaid diagrams and running header/footer images redo expensive parsing every pass and page
- **Locations:** `pkg/render/pdf/mermaid.go:26-60`, `pkg/render/pdf/running.go:220-283`
- **Problem:** `mermaidFonts()` reloads and registers 16 TrueType faces per diagram per TOC pass with no SVG cache (and no local panic recovery around `mermaid.Render`); `running.go` re-reads and re-parses header/footer images on every page.
- **Fix:** Cache `*text.Fonts` and rendered Mermaid SVGs (keyed by diagram source) on the builder across passes, wrap `mermaid.Render` in panic recovery returning a `pdf.mermaid` warning, and cache loaded running images/SVG forms across pages.
- **Acceptance criteria:**
  - Tests confirm Mermaid output stays identical, panics fall back cleanly, and multi-page documents with running logos load each theme image once.

#### AUD-18 — Over 1,100 lines of unused production code in `internal/pdfdisassembler` and renderers
- **Locations:** `internal/pdfdisassembler/crypt.go`, `internal/pdfdisassembler/internal/crypt/crypt.go`, `internal/pdfdisassembler/dump.go`, `internal/pdfdisassembler/text.go`, `pkg/render/html/{body,inline,list,toc}.go`
- **Problem:** `internal/pdfdisassembler` is imported only by `internal/gofpdi`, which rejects encrypted PDFs and never uses decryption, JSON dumping, or text extraction; HTML renderers contain dead `var _ =` import silencers.
- **Fix:** Delete unused `crypt`, `dump`, `text` files and unused `reader.go` entry points in `internal/pdfdisassembler` (keeping encrypted-PDF rejection intact) and remove dead `var _ =` silencers and unused imports in `pkg/render/html`.
- **Acceptance criteria:**
  - `go test -race ./...` and `make lint` pass; encrypted PDFs are still rejected by `internal/gofpdi`.

#### AUD-19 — Theme loading, math helpers, and doc helpers are duplicated between HTML and DOCX
- **Locations:** `pkg/render/html/{theme,math,doc}.go`, `pkg/render/docx/{theme,math,doc}.go`, `pkg/render/common/`
- **Problem:** Near-identical copies of theme pack resolution (importing `testing/fstest` in production code), LaTeX macro/eqref helpers, and caption/label/heading helpers exist in both `html` and `docx`.
- **Fix:** Consolidate shared helpers in `pkg/render/common` (and replace `testing/fstest.MapFS` in production code with a small pack FS helper in `pkg/theme` or `pkg/render/common`).
- **Acceptance criteria:**
  - No production code imports `testing/fstest`; HTML and DOCX both pass all existing tests using the shared helpers.

---

### Nice to have

#### AUD-20 — DOCX copies full binary images into Go strings, and math formatters allocate per token
- **Locations:** `pkg/render/docx/docx.go:82-85`, `pkg/render/docx/parts.go:153-167`, `pkg/render/docx/omml.go:78`, `pkg/render/pdf/mathtex/alphabets.go:7-83`
- **Problem:** `docx.part.data` is `string`, forcing full heap copies of up to 64 MiB per image right before zipping; `omml.go` and `mathtex/alphabets.go` allocate constant replacers/maps on every token/rune.
- **Fix:** Change `docx.part.data` to `[]byte`, and hoist the constant `strings.NewReplacer` and alphabet maps to package-level vars.
- **Acceptance criteria:**
  - All DOCX and `mathtex` tests pass unchanged; `go test -race ./...` is green.

---

## Phase 2 — Deferred audit scope (after AUD-01..AUD-20)

Once `AUD-01` through `AUD-20` and accompanying documentation updates are complete, run a dedicated audit covering:
1. Inherited HarfBuzz Go port: `pkg/text/textshape/ot` and `pkg/text/textshape/subset` (untrusted font parsing safety, slice-bounds panics, integer overflows, allocation bombs, fuzz coverage).
2. Generated Unicode tables and bidi implementation: `pkg/text/bidi/tables17.0.0.go`, `pkg/text/textshape/ot/ucd_table.go`, `ccc_table.go`, `use_table.go`, `tag_table.go`, and generator provenance/reproducibility.
3. Remaining third-party / external dependencies in `go.mod` (`mermaid-go`, `chroma/v2`, `brotli`, `uax29/v2`, `go-flags`, `yaml/v3`, `golang.org/x/sys`) and `patterns/` licence/safety hygiene.
