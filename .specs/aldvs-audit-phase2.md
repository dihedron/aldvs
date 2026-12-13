# Aldvs Codebase Audit — Phase 2 (Inherited & External Dependencies)

Date: 2026-12-13
Scope: Inherited HarfBuzz Go port (`pkg/text/textshape/ot`, `pkg/text/textshape/subset`), Unicode & bidi (`pkg/text/bidi`, generated `ot` UCD/OpenType tables), hyphenation & patterns (`pkg/text/hyphenation`, `pkg/text/lang`, `patterns/`), external `go.mod` dependencies (`mermaid-go`, `chroma/v2`, `brotli`, `uax29/v2`, `go-flags`, `yaml/v3`, `golang.org/x/sys`, indirect deps), and licence/release compliance (`NOTICE.md`, `licenses/`, `.goreleaser.yaml`).
Vulnerability scan: `govulncheck ./...` — **0 known vulnerabilities found**.

---

## Threat Model

Aldvs processes untrusted AsciiDoc documents, third-party theme packs (carrying custom `.ttf`/`.otf`/`.woff`/`.woff2`/`.ttc`/`.dfont` fonts, YAML manifests, and style files), and locale YAML files. It is usable both as a CLI (`cmd/aldvs`) and as an embeddable Go library under concurrent requests.

Key threats across inherited and third-party components:
- **T-OOM / Memory & Decompression Bombs:** tiny crafted fonts (16-byte `PairPos`, gzipped `SVG`, WOFF/WOFF2 pre-decompression `make`, `cmap` format 13, offset-aliased GSUB/GPOS/CBLC/sbix/gvar tables) or aliased/deeply nested YAML exhausting host memory (`DEP-01`, `DEP-06`, `DEP-07`, `DEP-09`).
- **T-CPU / Infinite Loops & Algorithmic DoS:** cyclic or DAG composite glyphs, `uint16`/`uint32` wraparound loops, Extension->ReverseChainSubst loops, `2^64` CFF/GSUB/GPOS recursion, Chroma `regexp2` per-token ReDoS amplification, and `O(N^2)` bidi/composite closure (`DEP-02`, `DEP-05`, `DEP-07`, `DEP-08`, `DEP-11`).
- **T-Crash / Process Availability:** unrecoverable Go stack overflows (cyclic CFF subrs / composite glyphs), fatal concurrent map panics (`Shaper.indicPlans`), and unhandled OOB/nil panics across `ot`, `subset`, `mermaid-go`/`gopkg.in/yaml.v3`, `chroma/v2` (`raku`), `bidi`, and `hyphenation` (`DEP-02`..`DEP-08`, `DEP-11`, `DEP-16`).
- **T-Race / Integrity:** unsynchronized shared state in `ot.Shaper`/`GSUB`/`GPOS`, `chroma/v2` `raku` lexer singleton, and `subset.Plan.Execute` under concurrent library calls (`DEP-04`, `DEP-08`, `DEP-15`).
- **T-Legal / Licence Compliance:** redistribution of unlicensed Romanian hyphenation patterns (`patterns/ro.txt`), missing Unicode License v3 / HarfBuzz Old-MIT notices, and missing EPL-2.0 (`elk-go`) and third-party licence texts in GoReleaser binary packages (`DEP-10`).

---

## Cross-Reference with Phase 1 (`AUD-01`..`AUD-20`)

The following Phase 2 observations overlap with fixes already implemented on standalone Phase 1 branches (not yet merged into `main`):
- `pkg/render/pdf/mermaid.go` missing panic recovery & 16× font re-parsing per diagram: addressed on `fix-aud-17-pdf-caching` (Phase 2 `DEP-08` tracks remaining `mermaid-go` upstream YAML v3 / config-limit issues and `chroma/v2` panics/ReDoS).
- `pkg/theme/show.go:setFlow` in-place YAML mutation: addressed on `fix-aud-08-concurrency-races`.
- `pkg/text/hyphenation/hyphenation.go:doHyphenate` `O(L^2)`/`O(L^3)` loop: addressed on `fix-aud-12-quadratic-cpu` (Phase 2 `DEP-16` tracks remaining parser bugs and unbounded cache).
- `pkg/text/lang/lang.go:LoadPatternFile` FD leak on error: addressed on `fix-aud-16-fd-leaks`.

---

## Tracking Table

| ID | Priority | Suggested Branch | Summary | Status |
| :--- | :--- | :--- | :--- | :--- |
| `DEP-01` | Must fix | `fix-dep-01-ot-oom-decompression-bombs` | Cap OT OOM/decompression/amplification bombs (`PairPos`, `SVG`, `WOFF`, `cmap13`, `GSUB`, offset aliasing) | done |
| `DEP-02` | Must fix | `fix-dep-02-ot-loops-and-recursion` | Fix OT stack overflows, `uint16`/`uint32` wraparound infinite loops, Extension+Type8 loop, and `2^64` GSUB/GPOS recursion | done |
| `DEP-03` | Must fix | `fix-dep-03-ot-slice-panics` | Fix 15 OOB and negative-slice panics in `pkg/text/textshape/ot` | done |
| `DEP-04` | Must fix | `fix-dep-04-ot-shaper-races` | Eliminate concurrent map crash and data races in `ot.Shaper`, `GSUB`, `GPOS`, and `shaperCache` | done |
| `DEP-05` | Must fix | `fix-dep-05-subset-cff-bombs` | Bound recursion depth and op budget in `subset` CFF/CFF2 subroutine walkers | done |
| `DEP-06` | Must fix | `fix-dep-06-subset-layout-oom-and-panics` | Skip dropped layout parsing in `subset`, cap layout aliasing OOM, fix PDF hot-path panics and `LoadFace` recovery | done |
| `DEP-07` | Must fix | `fix-dep-07-subset-instancing-safety` | Fix partial-instancing OOB/nil panics, multi-GB OOM bombs, and `O(N^2)` composite closure in `subset` | done |
| `DEP-08` | Must fix | `fix-dep-08-external-panics-and-redos` | Harden `mermaid-go` and `chroma/v2` boundaries against panics, `raku` race, and `regexp2` ReDoS | done |
| `DEP-09` | Must fix | `fix-dep-09-yaml-alias-and-depth` | Reject YAML aliases, cap AST depth, and bound YAML/locale file sizes | done |
| `DEP-10` | Must fix | `fix-dep-10-licence-and-ro-patterns` | Remove unlicensed `patterns/ro.txt` and fix Unicode-3.0, HarfBuzz, EPL-2.0, and GoReleaser licence compliance | done |
| `DEP-11` | Should fix | `fix-dep-11-bidi-quadratic-and-panics` | Fix 4 `O(N^2)` loops, empty-input panics, and `AppendReverse` truncation in `pkg/text/bidi` | done |
| `DEP-12` | Should fix | `fix-dep-12-unicode-version-and-compose` | Align Unicode tables to 17.0.0, add missing RTL scripts, and fix `ucd_table.Compose` perf & exclusions | done |
| `DEP-13` | Should fix | `fix-dep-13-table-generators-and-bloat` | Fix broken `//go:generate` directives, document table generators, and cut 179 KiB `ot` startup init bloat | done |
| `DEP-14` | Should fix | `fix-dep-14-textshape-fuzz-and-tests` | Add fuzz targets and `-race` concurrent tests for `ot` and `subset` with multi-format font seeds | done |
| `DEP-15` | Should fix | `fix-dep-15-subset-truncations-and-plan-race` | Fix silent integer truncations, 24-bit composite GIDs, and non-reentrant `Plan.Execute` in `subset` | done |
| `DEP-16` | Should fix | `fix-dep-16-hyphenation-parser-bugs` | Fix `DebugHyphenate` OOB panic, non-ASCII digits, trailing-dot digit drop, and unbounded pattern reader/cache | done |
| `DEP-17` | Nice to have | `fix-dep-17-gomod-hygiene` | Address duplicate YAML v3 parser, `mermaid-go` transitive bloat, and exact `go 1.27.5` patch pin | done |
| `DEP-18` | Nice to have | `fix-dep-18-textshape-dead-code` | Prune dead/duplicate inherited code in `pkg/text/textshape/{ot,subset}` and `pkg/text/bidi` | done |

---

## Detailed Findings

### Must fix

#### DEP-01 — OT parser OOM, gzip, WOFF/WOFF2, and GSUB expansion bombs
- **Locations:**
  - `pkg/text/textshape/ot/gpos.go:694-711` (`parsePairPosFormat2`)
  - `pkg/text/textshape/ot/svg.go:146-156` (`SVG.GlyphSVG`)
  - `pkg/text/textshape/ot/woff.go:26,123-156,329-342,598` (`decompressWOFF`, `decompressWOFF2`, `readExactly`)
  - `pkg/text/textshape/ot/cmap.go:789-799` (`cmapFormat13.collectMapping`)
  - `pkg/text/textshape/ot/shaper.go:727`, `pkg/text/textshape/ot/gsub.go:568,1092,3608`
  - `pkg/text/textshape/ot/{kern,cbdt,sbix,gsub,gpos,gdef,math,feature_variations}.go`
- **Problem:**
  1. `parsePairPosFormat2` computes `matrixSize := int(class1Count) * int(class2Count) * recordSize`. When `valueFormat1 == 0 && valueFormat2 == 0`, `recordSize == 0`, so `matrixSize == 0` passes on a 16-byte subtable with `class1Count = 65535, class2Count = 65535` and allocates `65535 * 65535 * 32B` (~137 GB).
  2. `SVG.GlyphSVG` calls unbounded `io.ReadAll(gz)` on gzipped SVG glyphs (gzip bomb -> OOM) and re-parses/re-inflates on every `GlyphColorSVG`/`GlyphHasInk` call.
  3. `woff.go:readExactly` runs `make([]byte, n)` up to 256 MiB *before* decompressing a single byte; `total += int(origLength)` / `streamSize += int(length)` overflows signed 32-bit `int` on `386`/`arm` (`.goreleaser.yaml:67`); peak RAM reaches ~768 MiB–1 GiB per font.
  4. `cmapFormat13.collectMapping` inserts up to 4 billion entries from a 12-byte group `[0, 0xFFFFFFFE]`.
  5. `Buffer` / `OTApplyContext` lack HarfBuzz's `HB_BUFFER_MAX_LEN_FACTOR` / `HB_BUFFER_MAX_OPS_FACTOR` caps: 30 chained 1->2 `MultipleSubst` lookups expand 1 glyph to `2^30` glyphs (~40 GB).
  6. Eager slice materialization with overlapping offsets multiplies memory to GB/TB scale in `kern.go` (passes `data[offset:]` instead of `data[offset:offset+length]`), `cbdt.go`, `sbix.go`, `gsub.go`, `gpos.go`, `gdef.go`, `math.go`, and `feature_variations.go`.
- **Fix:**
  - Skip `classMatrix` allocation when `recordSize == 0` (or read on demand).
  - Cap `SVG.GlyphSVG` with `io.LimitReader(gz, maxSVGSize+1)` (e.g. 8 MiB) and cache parsed `SVG` on `Face`.
  - Track WOFF totals in `uint64`, lower `maxWOFFSfntSize` (e.g. 64 MiB), and read via `io.ReadAll(io.LimitReader(r, int64(n)+1))` instead of upfront `make([]byte, n)`.
  - Clamp `cmapFormat12`/`13` `endCharCode` to `0x10FFFF`.
  - Enforce `maxLen = max(len*64, 16384)` and `maxOps = max(len*1024, 16384)` on shaping buffers.
  - Slice `kern.go` subtables to `data[offset:offset+length]` and enforce per-table allocation budgets or offset deduplication across eager table parsers.
- **Acceptance criteria:** Regression tests with crafted minimal payloads (16-byte `PairPos`, gzipped SVG bomb, 60-byte WOFF2 claiming 256 MiB, `cmap13` `[0, 0xFFFFFFFE]`, chained `MultipleSubst`, aliased `kern`/`CBLC`/`GSUB`) return errors cleanly under tight memory and time limits.

#### DEP-02 — OT infinite loops, stack overflows, and `2^64` contextual lookup CPU hangs
- **Locations:**
  - `pkg/text/textshape/ot/glyf.go:127-152`, `pkg/text/textshape/ot/outline.go:253-281`
  - `pkg/text/textshape/ot/cff_charstring.go:80-126`
  - `pkg/text/textshape/ot/cmap.go:755-763,779,795`, `pkg/text/textshape/ot/gsub.go:171`, `pkg/text/textshape/ot/gpos.go:1254`
  - `pkg/text/textshape/ot/gsub.go:338-370,2507,3886-3891`, `pkg/text/textshape/ot/ot_map.go:192,223-246`
  - `pkg/text/textshape/ot/ot_apply_context.go:122`, `pkg/text/textshape/ot/gsub.go:1092-1105,3608-3620`, `pkg/text/textshape/ot/gpos.go:2883-2902`
- **Problem:**
  1. `GetContourPointCount` and `compositeGlyphOutline` recurse on composite glyphs with no depth limit or component budget -> cyclic composite causes unrecoverable Go stack overflow; binary DAG causes `2^N` explosion.
  2. `CharStringInterpreter.execute` lacks the `cffMaxCallDepth=10` / `cffMaxOps=200000` caps used by `cff_outline.go`.
  3. `cmapFormat4.collectMapping` (`uint16` `endCode == 0xFFFF`), `cmapFormat12/13.collectMapping` (`uint32` `endCharCode == 0xFFFFFFFF`), `Coverage.Glyphs()`, and `ClassDef.Mapping()` (`GlyphID` `endGlyph == 0xFFFF`) wrap to `0` and loop forever.
  4. `parseGSUBLookup` leaves `lookup.Type = GSUBTypeExtension` (7) when unwrapping `ReverseChainSingleSubst` (8); forward loop + in-place apply without advancing `buf.Idx` spins at 100% CPU forever.
  5. Recursive `ContextSubst`/`ContextPos` lookups have depth 64 and no `maxOps` counter -> a 2-record self-call runs `2^64` iterations. Separately, `OTApplyContext.NestingLevel` initializes to `64` and counts *down* in GPOS while `gsub.go:1099,3615` checks `>= 64` (counting *up*).
- **Fix:** Cap composite recursion depth (32) and total components; enforce `cffMaxCallDepth`/`cffMaxOps` in `CharStringInterpreter`; iterate `uint16`/`uint32` ranges with wider types (`int`/`uint64`); set `lookup.Type = actualType` when unwrapping Extension (rejecting nested Extension); unify `NestingLevel` countdown and enforce `maxOps` on `OTApplyContext`.
- **Acceptance criteria:** Unit tests covering each infinite loop / stack overflow / exponential trigger terminate quickly without panic or hang.

#### DEP-03 — 15 out-of-bounds and negative-slice panics in `pkg/text/textshape/ot`
- **Locations:**
  - `font.go:142-162,175,199-209` (`parseDfont` negative `int16` `resourceListOffset` — directly crashes `aldvs theme check` via `pkg/theme/check.go:85`; `parseOffsetTable` unchecked `numTables`)
  - `cff.go:169-172` (`hdrSize > len(data)`), `cff.go:372-384` (`parseFDSelect` format 3 `end > numGlyphs`), `cff_charstring.go:365-378` (truncated `hintmask`/`cntrmask`)
  - `cbdt.go:164-182` (`first > last+1` -> negative `make`), `cbdt.go:332-346` (format 19 missing `imgLen < 4`)
  - `vmtx.go:63-76` (`numberOfVMetrics > numGlyphs` -> negative `make`), `vorg.go:22-29` (checks `< 6` then reads `data[6:8]`)
  - `gvar.go:137-149,172-177,244-253` (unchecked `startOffset > endOffset`, `serializedDataStart`, `serializedOffset`, `deltaDataStart`)
  - `gpos.go:459-488` (`parseSinglePos` format 1/2), `gpos.go:1162-1177` (`ParseClassDef` format 1), `gpos.go:2629-2639,2727-2737,3040-3048` (`glyphCount == 0` -> `make(..., -1)`)
  - `parse.go:97-113,164-183` (missing `< 0` guards), `shaper.go:896-944` (`Buffer.moveTo(i < 0)`), `cmap.go:434,495,569` (`uint32` wraparound), `glyf.go:69` (`Loca.GetOffset` `end < start` underflow)
  - `vowel_constraints.go:202-233` (`pos < 0`), `khmer_machine.go:25-34` & `myanmar_machine.go:24-33` (nil `buf` / short `categories`)
- **Problem:** Crafted font bytes or invalid arguments trigger runtime slice-bounds or negative-length panics across parsing, shaping, and table lookups.
- **Fix:** Add explicit bounds, sign, `uint64` overflow, and range-order guards at every listed location.
- **Acceptance criteria:** Targeted unit tests for all 15+ panic inputs return errors or safe zero values without panicking.

#### DEP-04 — Concurrent shaping data races and fatal concurrent map panic in `ot.Shaper` / `GSUB` / `GPOS`
- **Locations:**
  - `pkg/text/textshape/ot/indic.go:186-197`, `pkg/text/textshape/ot/shaper.go:1038` (`Shaper.indicPlans`)
  - `pkg/text/textshape/ot/shaper.go:1980-1982,2182-2184`, `use.go:109-111`, `normalize.go:334,377` (`reorderMarksCallback`, `composeFilter`)
  - `pkg/text/textshape/ot/gsub.go:1574-1593,1610-1641,1834-1853`, `pkg/text/textshape/ot/gpos.go:1483-1527` (`cachedFeatureList`, `cachedScriptList`, `FeatureList.cache`)
  - `pkg/text/textshape/ot/shaper.go:3517-3540` (unbounded global `shaperCache`)
- **Problem:** Two goroutines shaping concurrently with the same `*Shaper` (or same `*Font` via `ot.Shape`) trigger an unrecoverable Go runtime fatal error (`concurrent map read and map write`) on `s.indicPlans`, overwrite each other's normalization callbacks, and race on unsynchronized lazy caches in `GSUB`/`GPOS`/`FeatureList`. `shaperCache` also leaks `*Shaper` entries indefinitely.
- **Fix:** Pass `reorderMarksCallback` and `composeFilter` as parameters to `normalizeBuffer`; guard `s.indicPlans` with `sync.RWMutex`; synchronize or eagerly initialize `GSUB`/`GPOS`/`FeatureList` caches; remove or deprecate global `shaperCache`.
- **Acceptance criteria:** Concurrent `-race` test shaping Latin, Arabic, Hebrew, Devanagari, and USE strings simultaneously on one `*Shaper` and `*Face` passes cleanly.

#### DEP-05 — Subsetter unrecoverable stack overflow and `2^64` CPU bomb on CFF/CFF2 subroutines
- **Locations:** `pkg/text/textshape/subset/cff.go:191-308,320-401,688,749`, `pkg/text/textshape/subset/cff2.go:175`
- **Problem:**
  1. `computeHintsRecursive` recurses on `callsubr` (op 10) and `callgsubr` (op 29) with **no depth limit**. A 2-byte cyclic global subr `[32, 29]` causes an uncatchable fatal Go stack overflow during PDF font subsetting.
  2. Neither `collectSubrsFromCharString` (`maxSubrCallDepth = 64`) nor `computeHintsRecursive` enforces an operation budget or stack-size cap. A ~256-byte CFF where subr `i` calls subr `i+1` twice executes `2^64` calls (permanent CPU hang).
- **Fix:** Pass `depth int` (capped at `<= 16`–`32`), a shared `opsLeft *int` budget (e.g. `200000`, matching `cff2Flattener`), and a stack cap (`cffMaxArgs = 513`) through both walkers, returning an error when exceeded.
- **Acceptance criteria:** Cyclic and binary-tree CFF1/CFF2 subroutine tests fail cleanly with an error in milliseconds.

#### DEP-06 — Subsetter unconditional GSUB/GPOS aliasing OOM bombs and hot-path panics (`pkg/pdf`)
- **Locations:**
  - `pkg/text/textshape/subset/plan.go:206-236`, `plan_layout.go:158-224`, `layout_feature_variations.go:96-153`
  - `pkg/text/textshape/subset/plan_var.go:51-131` (`normalizeAxesLocation`)
  - `pkg/text/textshape/subset/cff2_instance.go:456,483-505,876,1184-1197`, `cff2.go:53`
  - `pkg/text/textshape/subset/cff.go:625-630,707-708`
  - `pkg/pdf/pdffont.go:134-161,274-299,511-685`
- **Problem:**
  1. `plan.go:206-236` unconditionally parses GDEF/GSUB/GPOS even when `pkg/pdf/pdffont.go:736` sets `FlagDropLayoutTables`. `parseLayoutTable` and `parseFeatureVariations` re-allocate on repeated offsets (cubic `Script->LangSys->Feature` aliasing allocates ~20 GB from ~30 KB) and `LookupList` omits bounds checking before `make([]layoutLookup, n)`.
  2. `normalizeAxesLocation` slices `normalizedMins[:1]` when `len(axes) == 0` and `avar` has data -> OOB panic.
  3. CFF2 `blend`/`vsindex` casts huge BCD floats (`1e30`, `NaN`) to `int` (`math.MinInt64`), bypassing `< 0` and `total > len(stack)` -> OOB slice panic.
  4. `subsetCFF` indexes `cff.FDArray[0]` when `IsCID && len(FDArray) == 0 && numOutputGlyphs == 0` -> OOB panic.
  5. `pkg/pdf/pdffont.go:LoadFace`, `CompactSubset`, and `finish` omit the panic recovery wrapper present in `NewFaceFromData`.
- **Fix:** Guard GDEF/GSUB/GPOS parsing behind `!p.shouldDropTable(tag)`; memoize parsed layout subtables by offset with an element budget and check `LookupList` length; return early on `len(axes) == 0`; validate `math.IsNaN` and upper bounds before float-to-int casts in CFF2; reject empty `FDArray` in `subsetCFF`; route `LoadFace` through `NewFaceFromData` and add defense-in-depth recovery in `CompactSubset`/`finish`.
- **Acceptance criteria:** Regression tests for every listed input return errors cleanly without OOM or panic.

#### DEP-07 — Subsetter partial-instancing panics, multi-GB OOM bombs, and `O(N^2)` composite closure
- **Locations:**
  - `pkg/text/textshape/subset/gvar_instance.go:90-95`
  - `pkg/text/textshape/subset/layout_varstore.go:378,392-411`, `item_variations.go:335-350,521-535`, `hvar.go:300-330`
  - `pkg/text/textshape/subset/plan_avar2.go:134-137`, `avar2.go:383-420`
  - `pkg/text/textshape/subset/cff2_partial.go:120-141`, `pkg/text/textshape/ot/hvar.go:271-279`, `tuple_variations.go:167-228`, `item_variations.go:210-228`
  - `pkg/text/textshape/subset/plan.go:327-351` (`computeCompositeGlyphClosure`)
- **Problem:**
  1. `instantiateGvar` skips the `g.sharedTuples != 0` check -> 24-byte `gvar` triggers an 8.5 GB allocation or OOB panic.
  2. `varStoreSubtableCount` does not verify `len(data) >= 8+4*count` -> OOB panic in `createFromItemVarStore` and 65535 map/slice allocations.
  3. `computeAvar2ReachableRanges` dereferences nil `vd`; `subsetAvar2Tail` indexes `t.deltasX[inner]` with `itemCount == 0`.
  4. Unported HarfBuzz `HB_BUDGET_*` caps allow 5.3 GB allocs in `newCFF2InstancingPlan` (with unchecked `RegionIndexCount` in `ot/hvar.go:271-279`), 2.4 GB allocs in `decompileTupleVariations`, and `3^numAxes` exponential splitting in `changeAxisLimits`.
  5. `computeCompositeGlyphClosure` re-scans the entire `glyphSet` per pass -> `O(N^2)` on nested composite chains.
- **Fix:** Add `&& g.sharedTuples != 0`; bounds-check `varStoreSubtableCount` and `RegionIndexCount`; guard `vd == nil` and `inner < itemCount`; wire `hbBudgetSpend` into `decompileTupleVariations`, `changeAxisLimits`, and `newCFF2InstancingPlan`; convert `computeCompositeGlyphClosure` to a BFS/DFS worklist.
- **Acceptance criteria:** Regression tests confirm no panics/OOMs on malformed `gvar`/`ItemVariationStore`/`avar2`/`CFF2` inputs and linear scaling on deep composite chains.

#### DEP-08 — External library crashes and ReDoS at `aldvs` boundaries (`mermaid-go`, `chroma/v2`)
- **Locations:**
  - `pkg/render/pdf/mermaid.go:16,26-61` -> `github.com/f1sherb0y/mermaid-go@v0.1.0` -> `gopkg.in/yaml.v3@v3.0.1`
  - `pkg/render/{pdf,html,docx}/highlight.go` -> `github.com/alecthomas/chroma/v2@v2.27.0` (`lexers/raku.go:460-480,1439-1441`, `regexp.go:375,502-512`)
- **Problem:**
  1. `mermaid-go` unmarshals untrusted diagram frontmatter/node metadata with legacy `gopkg.in/yaml.v3@v3.0.1`, which panics on unhashable merge-key maps (`<<: {}` with non-scalar key). `mermaid-go` also allows untrusted frontmatter to override `maxEdges` and `packet.bitsPerRow <= 0` (10k-row SVG expansion) and has no document-level diagram cap. (Note: `AUD-17` already wraps `mermaid.Render` in `recover()` and caches `*text.Fonts` per builder.)
  2. Chroma's `raku`/`perl6` lexer panics on unclosed `=begin` pod blocks (nil dereference on `match.Runes()`, with no `MatchTimeout`) and mutates global singleton `state.Rules[stateName][0]` without locking (concurrent data race). None of the three `highlight.go` callers recover panics.
  3. Chroma sets `regexp2` `MatchTimeout = 250ms` per single token match; on timeout it silently advances 1 rune and retries, allowing a 256 KiB code block to stall CPU for minutes.
- **Fix:**
  - Wrap Chroma tokenise/format in `defer recover()` across `pdf`, `html`, and `docx` (falling back to plain text), and deny-list or serialize stateful buggy lexers (`raku`/`perl6`) until fixed upstream.
  - Stream `it()` tokens with a per-block and per-document byte/wall-clock deadline instead of eager `it.Tokens()`.
  - Cap diagram count per document and tighten `maxMermaidBytes` (e.g. 64 KiB); track upstream `mermaid-go` migration off `gopkg.in/yaml.v3` and `secure` config enforcement.
- **Acceptance criteria:** Crafted `[mermaid]` YAML merge-key inputs, `[source,raku]` unclosed `=begin` under `-race`, and pathological regex code blocks fall back cleanly without panicking, racing, or hanging. Follow-up (v0.14.1): a listing set plain because it passed a highlighting limit (64 KiB a listing, 1 MiB a document, 2 seconds) or has an unsafe lexer is reported once per document, in PDF, Word and HTML, as rule P-10 of `aldvs-pdf.md` asks.

#### DEP-09 — YAML alias validation bypass and `O(depth^2)` nesting DoS in themes and locales
- **Locations:**
  - `pkg/render/pdf/themeload.go:108-120,325-358,441-478`
  - `pkg/render/docx/theme.go:172-194`
  - `pkg/theme/manifest.go:108-141,304-337`
  - `pkg/theme/show.go:23-61`
  - `internal/command/lang/lang.go:129`, `pkg/locale/catalog.go:64`
- **Problem:**
  1. `spelled`, `name`, and `checkKnown` skip `yaml.AliasNode`, allowing untrusted themes to bypass key/colour/font validation and expand aliases (~100 MiB) during `tree.Decode(t)`.
  2. `go.yaml.in/yaml/v3` allows nesting up to depth 10,000; recursive `path + "." + key` concatenation in `spelled`, `flatten`, and `leaves` allocates `O(depth^2)` memory (multi-GB) inside `maxManifestBytes` (1 MiB) or `maxStyleBytes` (32 MiB).
  3. Locale YAML reads (`lang.go:129`, `catalog.go:64`) are completely unbounded.
- **Fix:** Add one shared AST validator right after `yaml.Unmarshal` into `yaml.Node` rejecting `yaml.AliasNode` and capping nesting depth (e.g. 32); enforce a tighter cap (e.g. 1 MiB) for YAML style files and locale files.
- **Acceptance criteria:** Unit tests confirm YAML alias bombs, deeply nested theme YAML (>32 levels), and oversized locale YAML files are rejected promptly.

#### DEP-10 — Unlicensed `patterns/ro.txt` redistribution and missing Unicode-3.0 / EPL-2.0 / third-party binary release notices
- **Locations:**
  - `patterns/ro.txt`, `patterns/LICENSE-ro.md`, `patterns/LICENSE-*.md`, `patterns/README.md`, `custom.mk:90-93`
  - `NOTICE.md`, `licenses/hyph-utf8-patterns.md`, `licenses/FONTS.md`, `licenses/`
  - `.goreleaser.yaml:74-76,96,113-114`
  - `pkg/text/textshape/harfbuzz-tests/fonts/`
- **Problem:**
  1. `patterns/ro.txt` has `licence: [None]` (`patterns/LICENSE-ro.md:49`: *"do not assume a right to use or redistribute this file"*), yet is committed in git and packaged by `make patterns` (`custom.mk:90-93`, which also accidentally archives `patterns/embed*.go`).
  2. `pkg/text/bidi/testdata/Bidi*.txt.gz` and UCD-derived tables require retaining the **Unicode License v3 (`UNICODE-3.0`)** notice, which is missing from `licenses/` and `NOTICE.md`.
  3. `github.com/d2lang/elk-go` (compiled in via `mermaid-go`) is **EPL-2.0** (weak copyleft). Binary distributions must include the EPL-2.0 licence text and source-availability notice; Apache-2.0/MIT/BSD deps likewise require notices. `.goreleaser.yaml` omits `licenses/` from archives and omits `LICENSE` and `licenses/` from `nfpms` (which also declare only `license: "BSD-3-Clause"`). `NOTICE.md` omits `gopkg.in/yaml.v3`, HarfBuzz Old-MIT (`licenses/harfbuzz-Old-MIT.txt`), and `/v2` on `uax29`.
  4. 21 `patterns/LICENSE-*.md` files falsely link `MPL-1.1.txt` (likely substring match on `IMPLIED`); `licenses/hyph-utf8-patterns.md` and `licenses/FONTS.md` contain stale claims contradicting `patterns/embed.go` and embedded PDF fonts; 204 test fonts in `harfbuzz-tests/fonts/` have no licence manifest.
- **Fix:** Remove `patterns/ro.txt` and `patterns/LICENSE-ro.md`; exclude `*.go` in `custom.mk:92`; add `licenses/Unicode-3.0.txt`, `licenses/EPL-2.0.txt`, and Go dependency notices; update `NOTICE.md`, `licenses/FONTS.md`, `licenses/hyph-utf8-patterns.md`, and the 21 spurious MPL links; bundle `LICENSE` and `licenses/` in GoReleaser archives and `nfpms` with accurate SPDX metadata; document `harfbuzz-tests/fonts/` provenance.
- **Acceptance criteria:** `make patterns` excludes `ro.txt` and `*.go`; release packages include all required licence texts (`BSD-3-Clause`, `MIT`, `Old-MIT`, `Apache-2.0`, `EPL-2.0`, `UNICODE-3.0`, `OFL-1.1`).

---

### Should fix

#### DEP-11 — Quadratic DoS, empty-slice panics, and invalid-UTF-8 truncation in `pkg/text/bidi`
- **Locations:** `pkg/text/bidi/core.go:204-233,498-500,507-518,554-575,585-600`, `bracket.go:150,171`, `prop.go:85-86,148-149`, `bidi.go:220-231,295-307,325-327,414-437`
- **Problem:**
  1. Four `O(N^2)` loops: `determineMatchingIsolates` (nested scan per unmatched `LRI`/`RLI`/`FSI`), Rule W2 and W7 (backward scan per `EN` digit), Rule W5 (`ET` run rescanned for every `$`), and `locateBrackets` (`sort.Sort(p.pairPositions)` inside loop on every `bpClose`).
  2. `Lookup`/`LookupString` panic on empty input; `Paragraph.RunAt` and `Ordering.Direction` panic on empty paragraph or before `Order()`.
  3. `AppendReverse` allocates `len(in)` bytes then copies `string(inRunes)`, silently truncating the tail when invalid UTF-8 expands 1B -> 3B (`U+FFFD`); doc comments falsely promise modifier preservation. `Paragraph.Line` ignores `DefaultDirection`.
- **Fix:** Replace the 4 quadratic loops with linear stack/state passes and hoist `sort.Sort` after the bracket loop (changing `return` on line 150 to `break`); guard empty slices; use `append(out, string(inRunes)...)` and correct doc comments; honor `p.opts` in `Line`.
- **Acceptance criteria:** All UAX #9 `BidiTest.txt` and `BidiCharacterTest.txt` tests pass; 50k-char isolate/digit/currency/bracket inputs finish in milliseconds; empty and invalid-UTF-8 inputs do not panic or truncate.

#### DEP-12 — 3-way Unicode version skew (16.0/17.0/18.0), broken `Compose` linear scan & exclusions, and missing RTL scripts
- **Locations:** `pkg/text/textshape/ot/mirror.go:1-2`, `use_table.go:6-17`, `unicode_script.go:53-102`, `ucd_table.go:434-13739`, `normalize.go:603-626,667`
- **Problem:**
  1. `mirror.go` is Unicode **16.0.0** and `use_table.go` mixes **18.0.0** with **17.0.0**, while Go 1.27.5 stdlib, `pkg/text/bidi`, `uax29/v2`, and the remaining `ot` tables are **17.0.0**.
  2. `GetHorizontalDirection` stops at Unicode 14.0 (`Ougr`) and misses RTL scripts `Gara` (16.0) and `Sidt` (17.0) despite `ucd_table.go` recognizing them.
  3. `decompositionMap` contains 11,172 dead Hangul entries (84.3%) already computed algorithmically; `Compose` linearly iterates all 13,253 map entries on every non-Hangul composition attempt, includes Unicode `Full_Composition_Exclusion` entries (while `normalize.go` only hardcodes 8 Indic codepoints), and matches duplicate CJK compatibility singletons non-deterministically when `second == 0`.
- **Fix:** Regenerate `mirror.go` and `use_table.go` from Unicode 17.0.0; add `'Gara'` and `'Sidt'` to `GetHorizontalDirection`; strip Hangul from `decompositionMap`, reject `second == 0`, and replace linear `Compose` scan with a canonical composition table excluding `Full_Composition_Exclusion`.
- **Acceptance criteria:** All UCD tables report Unicode 17.0.0; `GetHorizontalDirection` returns RTL for `Gara`/`Sidt`; `Compose` is `O(1)`/`O(log n)`, deterministic, and matches UCD `CompositionExclusions.txt`.

#### DEP-13 — Broken `//go:generate` directives, non-reproducible tables, and 179 KiB CLI startup init bloat
- **Locations:** `pkg/text/bidi/bidi.go:5`, `pkg/text/textshape/ot/{arabic_pua_table,normalize,ucd_table,tag_table,emoji_table}.go`, `pkg/text/textshape/ot/*_machine.rl`
- **Problem:**
  1. `//go:generate` in `bidi.go:5`, `arabic_pua_table.go:3`, and `normalize.go:3` fail because all referenced generators (`gen.go`, `cmd/gen-*`) are absent from the repo; Ragel `.rl` files lack documented version/flags.
  2. `ot.init` and `ot.map.init.*` compile to **179 KiB** of `.text` executed on every CLI invocation (even `aldvs version`) to populate package-level maps; `getScriptTag` is a 1,972-line unsorted `switch` (28 KiB `.text`). Exported `BCP47ToOpenType`, `OpenTypeToBCP47`, and `VowelConstraints` are mutable global maps. Dead tables (`gcFromString`, `scriptTagMap`, `extendedPictographicRanges`, `OpenTypeToBCP47`, `TagToLanguage`) remain compiled into `bin/aldvs`.
- **Fix:** Replace broken `//go:generate` directives with working generators or documented regeneration steps; convert static lookup maps and `getScriptTag` to sorted read-only slices with binary search; drop unused tables and protect remaining exported lookups behind accessor functions.
- **Acceptance criteria:** `go generate ./...` succeeds (or has no broken directives); `ot` init size drops substantially; all `ot` and `harfbuzz-tests` pass.

#### DEP-14 — Zero fuzz targets in `pkg/text/textshape/{ot,subset}` and 20.9% `ot` coverage
- **Locations:** `pkg/text/textshape/ot/`, `pkg/text/textshape/subset/`, `pkg/pdf/loaders_fuzz_test.go`
- **Problem:** `pkg/text/textshape/ot` (77.6 kLOC) has 20.9% statement coverage and zero fuzz targets; `pkg/text/textshape/subset` has zero fuzz targets; `pkg/pdf/loaders_fuzz_test.go` seeds only `.ttf` files (no CFF1, CFF2, WOFF/WOFF2, TTC, DFONT, variable fonts, MATH, or color tables) and never exercises `Shape`, `GlyphOutline`, `GlyphColorSVG`, or variable instancing.
- **Fix:** Add `FuzzParseFontAndTables`, `FuzzShape` in `pkg/text/textshape/ot`, and `FuzzSubset` in `pkg/text/textshape/subset`, seeded with all supported font formats; add a concurrent `-race` shaping test.
- **Acceptance criteria:** All fuzz targets run cleanly in `go test -fuzz=... -fuzztime=30s` and pass in default `go test ./...` seed regression mode.

#### DEP-15 — Subsetter silent integer truncations, malformed output edge cases, and non-reentrant `Plan.Execute`
- **Locations:** `pkg/text/textshape/subset/{execute.go:247,cff1_writer.go:239,280,309,cff2.go:206,282,351,cff2_downgrade.go:393-395,glyf_instance.go:275,658,stat.go:180,gdef.go:55,328}`
- **Problem:** Silent `uint16`/`int16` truncations on large `cmap` format 4 subtables (`segCount > 8190`), Private DICTs (`> 32767`), `VarStoreData` (`> 65535`), `STAT` axis values (`> 65535`), and CFF2->CFF1 downgrade with `> 255` FDs; `glyf_instance.go` ignores 24-bit composite GID flag `0x2000`; `Plan.Execute()` mutates fields on `*Plan` (`layoutVariationIdxDeltaMap`, `hasGDEFVarStore`, `instMetrics`), making concurrent reuse unsafe.
- **Fix:** Add overflow checks / wider encodings (or fall back to `cmap` format 12), handle `compositeGIDIs24Bit`, and move per-execution mutable state into a local struct inside `Execute()`.
- **Acceptance criteria:** Edge-case unit tests verify clean errors/valid encoding and concurrent `Plan.Execute()` passes under `-race`.

#### DEP-16 — Hyphenation pattern parser bugs (`DebugHyphenate` panic, non-ASCII digits, trailing-dot digit drop, unbounded `New(r)`)
- **Locations:** `pkg/text/hyphenation/hyphenation.go:38-86,108-141,194-201`
- **Problem:** (Complements `AUD-12` quadratic fix and `AUD-16` `lang.go` FD leak fix.)
  1. Patterns with `>= 2` dots after index 0 (`a..b`) panic OOB in `DebugHyphenate`.
  2. `unicode.IsDigit(v)` followed by `byte(prev) - '0'` corrupts priorities on non-ASCII Unicode digits (`U+0660`).
  3. Digits immediately before a trailing `.` are silently dropped (affecting 3 real patterns in `patterns/sk.txt:1678,1679,2445`).
  4. `New(r)` has no input/pattern cap, and `l.hyphenatedWords` grows without bound across unique words.
- **Fix:** Validate ASCII digits `'0'..'9'`, preserve pre-dot digits, reject malformed dots and guard `i < len(pat)` in `DebugHyphenate`, bound `New(r)` size/pattern count, and cap `hyphenatedWords` cache entries.
- **Acceptance criteria:** Unit tests verify `sk.txt` trailing-dot patterns, malformed patterns, non-ASCII digits, and bounded memory growth.

---

### Nice to have

#### DEP-17 — Duplicate YAML v3 parser, heavy `mermaid-go` transitive tree, and exact `go 1.27.5` patch pin
- **Locations:** `go.mod:3,6-20`, `pkg/render/pdf/mermaid.go`
- **Problem:**
  1. Both `go.yaml.in/yaml/v3@v3.0.6` and archived `gopkg.in/yaml.v3@v3.0.1` (via `mermaid-go`) compile into `aldvs`.
  2. `mermaid-go@v0.1.0` (13 MB) vendors a full duplicate of `go-text/typesetting` (HarfBuzz + OpenType + UAX#14/29) and pulls in EPL-2.0 `d2lang/elk-go` (3.3 MB) and `golang.org/x/image` (18 MB, solely for `math/fixed`).
  3. `go.mod:3` pins exact patch `go 1.27.5` instead of `go 1.27.3` (minimum required by deps), forcing library consumers on `1.27.3`–`1.27.4` to download a newer toolchain.
- **Fix:** Lower `go.mod` directive to `go 1.27.3` (when compatible with stdlib usage); track upstream `mermaid-go` improvements (migrating to `go.yaml.in/yaml/v3`, slimming `x/image` and vendored shaping deps) or consider isolating optional Mermaid support behind a build tag/subpackage if binary size or EPL-2.0 becomes a constraint.
- **Acceptance criteria:** `go.mod` uses the minimum needed Go version; dependency decisions are recorded in `.specs/`.

#### DEP-18 — Prune dead/duplicate inherited code in `pkg/text/textshape/{ot,subset}` and `pkg/text/bidi`
- **Locations:** `pkg/text/textshape/ot/{gvar.go,metrics.go,math.go,gsub.go,gpos.go,glyf.go,shaper.go}`, `pkg/text/textshape/subset/`, `pkg/text/bidi/tables17.0.0.go:17-182`
- **Problem:** Significant inherited code is unused or duplicated inside `aldvs`:
  - `ot`: `gvar.go` duplicates `gvar_apply.go` (and has the bugs in `DEP-03`), `metrics.go:ParsePost` duplicates `post.go:ParsePostTable`, `math.go:parseCoverage` duplicates `gsub.go:ParseCoverage`, plus unused legacy slice-based `GSUB`/`GPOS` entrypoints, `InstanceSimpleGlyph`, `shaperCache`, and stub `GetGlyphName`.
  - `subset`: ~55–60% of the package (partial instancing: `fvar.go`, `avar2.go`, `plan_avar2.go`, `gvar*.go`, `iup.go`, `item_variations.go`, `hvar.go`, `mvar.go`, `stat.go`, `cff2_partial.go`, `instancer_solver.go`) is unused outside unit tests.
  - `bidi`: 4 unused unexported lookup methods in `tables17.0.0.go:17-182`.
- **Fix:** Consolidate duplicate `ot` parsers first (`gvar` -> `gvar_apply`, `ParsePost`, `parseCoverage`) and remove dead `bidi` lookup methods; evaluate whether to keep full HarfBuzz subsetter parity (if `pkg/text/textshape` is a public library) or trim unused partial instancing.
- **Acceptance criteria:** `go test -race ./...` and `harfbuzz-tests` remain green after deduplication.
