# Mermaid: an in-repo, maintained copy of mermaid-go

Status: approved by the owner on 2026-12-16; built on branch `mermaid-fork`, with the fixes of the audit of the same day (M3 to M12). Origin: the arrowhead gaps found in the oreilly showcase (aldvs 0.18.3), which were patched by replacing strings in the SVG that the library writes (`fixMarkers`). Backlog B-52.

## Goals

- `github.com/f1sherb0y/mermaid-go v0.1.0` (MIT) lives in the repository as `internal/mermaid`, and aldvs maintains it.
- Defects of the library are fixed in its source, not by post-processing its output.
- The licence texts the copy needs are kept and shipped.

Non-goals: tracking upstream (no upstream releases are expected to be merged; a merge is a manual change), new diagram types, a public API (the package is `internal`).

## What is copied

Everything of the module at v0.1.0 except `cmd/`, `tools/`, `docs/`, `DESIGN.md`, `go.mod` and `go.sum`: the Go sources, their tests (35 files) and the `testdata/` they read (2.3 MB), `LICENSE`, `LICENSES/`, `NOTICE.md`, `README.md`. The import path is rewritten to `github.com/dihedron/aldvs/internal/mermaid`. The module's own dependencies (`github.com/d2lang/elk-go`, `golang.org/x/image`, `gopkg.in/yaml.v3`) move into `go.mod` as direct requirements. The embedded copy of go-text/typesetting (`internal/mermaid/internal/typesetting`) stays inside it.

## Changes to the library so far

| ID | Change | Why |
|---|---|---|
| M1 | `render/markers.go`: heads `extensionStart-margin`, `extensionEnd-margin` and `barbEnd-margin` are drawn so that their tip meets the end of the edge | the edge is pulled back by `markerOffsets` (17.25 for extension, 5.5 for the barb) as for the long classic head, while the neo look draws a shorter head: the triangle stopped 9 short of the box, the barb went 2 into it |
| M2 | `fixMarkers` and its string replacements in `pkg/render/pdf/mermaid.go` are removed | M1 does it at the source |
| M3 | `render.Render` refuses a node that is its own ancestor (`checkParents`: "box X contains itself") | the walks up the parent chain (`prepare`, `commonAncestor`) never ended: `state Review { Submitted --> Review }` or `namespace A { class A }` hung the whole build |
| M4 | `packet.bitsPerRow` below 1 is 32, above 256 is 256 | 0 divided by zero; -1 drew 5.6 MB from 16 bits |
| M5 | front matter and node metadata are read with `go.yaml.in/yaml/v3` instead of the archived `gopkg.in/yaml.v3` | the old one panics on a merge key with a list as a key; the new one returns an error. One YAML parser in the binary instead of two |
| M6 | `render/markers.go`: `refX` of `compositionStart-margin` and `aggregationStart-margin` 15 to 18, `compositionEnd-margin` 3.5 to 1, `dependencyStart-margin` 4 to 7, `dependencyEnd-margin` 16 to 12 | the heads stopped 2.75 to 4 px short of the box, as M1 |
| M7 | `mindmap` and `kanban` are registered | finished upstream but left out; both draw |
| M8 | `sequence` returns the errors of `addActor` and `addSignal` it dropped (a participant in two boxes) | mermaid.js throws there |
| M9 | `color` returns the error of a channel set on the wrong model instead of leaving the colour unchanged | an error dropped |
| M10 | tests that needed the author's unpublished data (`render/corpus_test.go`, `render/replay_test.go`, `dagre/trace_test.go`, the Chrome widths of `text`) and the code only they used (`render.LoadData`, the JSON readers of `Node`, `Edge`, `StrList`, `text.Fonts.AddFile`) are removed; the tests that only lacked a font run with Noto Sans (`datatest.Fonts`); a corpus smoke test and `FuzzRender` are added | the renderer was at 3.7% coverage, 21 tests always skipped |
| M11 | dead code reported by the linters is removed (`diagram.types`, `render.trimRight`, `render.endAngle`, `classicBarb`, five unused fields) | lint of the whole module |
| M12 | (until M13) `internal/mermaid/internal/typesetting` is left out of golangci-lint; ST1005 and the QF quick fixes of staticcheck are left out for `internal/mermaid` | the copy of go-text is to be replaced (`.specs/aldvs-mermaid-text.md`); the port keeps mermaid.js's messages word for word and its conditions as written |
| M13 | `text` measures with `pkg/text/textshape` and breaks lines with `pkg/text/linebreak`; `internal/typesetting` (the copy of go-text) and `golang.org/x/image` are removed | `.specs/aldvs-mermaid-text.md` |
| M14 | `fcose` counts the entries of its repulsion grid as `int64` and returns `ErrInvalid` past 2^24 | a chain of nested architecture groups, each covering many cells, overflowed `int32`: `slice bounds out of range` |
| M15 | `xychart` finds a category's position in a map built once per axis | `axis.at` rebuilt the category list on every call, O(n^3): 1,600 categories took 10 s, 64 KiB more than 60 s |
| M16 | `render.Render` refuses more edges than `maxEdges` (500) for every diagram it draws (class, ER, state, requirement, mindmap, kanban; flowchart already did) | the ELK layered layout is about cubic: ER with 3,200 edges took 74 s; a mindmap of 1,600 nodes 43 s |
| M17 | the keys listed in `secure` are dropped from a document's front matter and directives; a source longer than `maxTextSize` (50,000) is an error | mermaid.js does both; without them a document could raise `maxEdges` and lift every other limit |
| M18 | `architecture` refuses more than 250 services, junctions and groups | its layout is about n^2.6: 400 took 6.3 s, 800 took 38 s |
| M19 | `unsafeURL` refuses `data:` URLs in `href` and `src` of labels | CodeQL `go/incomplete-url-scheme-check` |
| M20 | `icons.Register` and `text.Fonts.Runs`, used by nothing, are removed | dead code |
| M21 | the jison lexers match a rule that starts with `.*` once per line (`jison.compileLine`, `Scanner.matchLine`) and state's `\w+\s+\w+.*?\{` with a scan of the input (`jison.Scan`, `Scanner.NextOf`); both give the regexp's result at every position (`TestLineRules`, `TestTwoWordsThenBrace`) | each such rule read the rest of the line at every word: one line of 32 KiB took more than 30 s in class, state, ER and flowchart |
| M22 | `render.Render` refuses more than 1,000 nodes | elk-go sorts each layer by insertion (as ELK does, so a faster sort could change layouts); unconnected nodes share one layer: 9,000 states took 20 s, 7,000 flowchart nodes 7.6 s; reported upstream as d2lang/elk-go#15 |
| M23 | timeline: the title and the axis are placed from the box of the nodes as mermaid's getBBox gives it (by its width, before the title and the axis), the title's 4ex is the regular face's, an event's dashed line lies under its events, and the view box leaves the arrowheads out (SVG markers) | `tools/mermaidlab`: every timeline was 204 px wider than mermaid.js's, its title shifted (score 72%); now the same size, at most 0.6% of pixels |

Coverage of `internal/mermaid` without its copy of go-text: 88.6% (render 79.8%). `FuzzRender` ran 2.25 million inputs in 5 minutes without a failure.

## Threat model

Inputs are documents, possibly untrusted: the diagram source and its front matter are parsed by this code.

| ID | Threat | Mitigation |
|---|---|---|
| T1 | Supply chain: a copy of 110k lines is not reviewed, and a later change is hidden in a large diff | the copy is one commit of its own with only the import rewrite and the deletions, so that `diff` against `$GOMODCACHE/github.com/f1sherb0y/mermaid-go@v0.1.0` shows exactly the changes; every later change is a commit of its own and is listed in this spec |
| T2 | Denial of service or crash on hostile diagram source (panics, endless loops, huge sizes, layouts that grow faster than n^2) | `mermaidRenderSafe` recovers from panics; the source is capped at 64 KiB and a document at 64 diagrams (`pdf.mermaid`, DEP-08), a diagram at `maxTextSize` characters, the edges at `maxEdges`, the nodes at 1,000 and architecture at 250 nodes, and a document cannot raise them (M16 to M18, M22); loops and overflows found are fixed at the source (M3, M4, M14, M15) and `FuzzRender` with a time limit per input guards against new ones; a goroutine in an endless loop cannot be stopped from outside, so a time limit in the PDF renderer would not help |
| T3 | Licence breach: ported code without its notice | `internal/mermaid/{LICENSE,NOTICE.md,LICENSES}` stay in the tree; `licenses/mermaid-go-*.txt` ship the same texts (flat: the archive and package globs take `licenses/*`) in the archives and packages; `NOTICE.md` names the fork |
| T4 | Vulnerable dependencies stay unseen | `make vuln` covers the three dependencies now direct in `go.mod`; `elk-go` (EPL-2.0) is still used unmodified |
| T5 | Maintenance burden: the copy rots | accepted; the tests and the corpus of the library run in `go test ./...`, and coverage of every changed line is 80% or more |

## Acceptance criteria

1. `go build ./...`, `go test ./...` and `make lint` pass; no import of `f1sherb0y/mermaid-go` or `gopkg.in/yaml.v3` is left.
2. The SVG of an extension arrow (both directions) and a state barb has the paths of M1 (test `TestMermaidHeadsTouchTheBox`); every neo head of a class diagram meets its box within 0.5 px (`TestMarginHeadsMeetTheBox`).
3. The inputs of M3, M4 and M5 are errors or drawings, never a hang or a panic (`render_test.go`); mindmap and kanban draw (`TestMindmapAndKanban`).
4. `licenses/mermaid-go-*.txt` hold all licence texts of the library; `NOTICE.md` says the code is in the repository.
5. The PDFs of the test suite do not change except for the heads of M1.
6. `make secrets` and `make vuln` are clean.
7. The inputs of M14 to M18 are errors or drawings within 10 s, never a panic (`TestLimits`); front matter cannot raise `maxEdges` or `maxTextSize`.

## Lab: comparison with mermaid.js

`tools/mermaidlab` draws every `.mmd` under `internal/mermaid` (or the directories given) with mermaid.js 12.2.0 in headless Chrome and with this package, and ranks the differences in a report (`build/mermaidlab/report.html`, `results.json`). Both sides measure and draw text with Noto Sans under the names the themes use, and the page is 1600 px wide, the width a gantt takes here. The score of a diagram is the larger of the share of inked 4x4 blocks that differ (both drawn at mermaid.js's width) and the relative difference of the view boxes; the report also lists the words only one side draws and the errors. It is a measure, not a test: run it by hand after a change to a layout (`cd tools/mermaidlab && npm install --ignore-scripts && node lab.mjs`); the 611 distinct diagrams take a few minutes.

Threat model: the npm packages are pinned (`package.json`, `package-lock.json`) and installed without their scripts; Chrome runs with its sandbox, and the page may fetch nothing but the lab's own server on 127.0.0.1, which serves only mermaid.min.js, the Noto Sans files and the SVGs of this run. The diagrams are the repository's own test data.

## Documentation

`NOTICE.md`, `licenses/mermaid-go-NOTICE.md`, `.specs/aldvs-pdf.md` (PM-1), `.specs/aldvs-backlog.md` (B-52), the manual (Mermaid diagrams), `internal/mermaid/README.md`.
