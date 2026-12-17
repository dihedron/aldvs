# Mermaid diagram types the port lacks (B-57)

Status: approved 2026-12-16.

## Context

`internal/mermaid` draws the mermaid.js 12.2.0 types aldvs needed first. Ten types are detected but not drawn: `diagram.Detect` returns "diagram type X is not supported yet", and aldvs shows the source instead. These are 141 of the 611 diagrams in `tools/mermaidlab`. This spec covers porting them, one type at a time, from mermaid.js 12.2.0 (MIT, already attributed in `internal/mermaid/LICENSES`).

## The types

Sizes are lines of mermaid.js 12.2.0 `dist` code (parser, database and renderer), read as data from `tools/mermaidlab/node_modules`. Lab is the count of diagrams in the corpus.

| Type | Keyword | Status in 12.2.0 | Parser | Layout | Size | Lab |
| --- | --- | --- | --- | --- | --- | --- |
| C4 | `C4Context`, `C4Container`, `C4Component`, `C4Dynamic`, `C4Deployment` | stable | jison | own (rows of boxes, boundaries) | 2,507 | 7 |
| block | `block`, `block-beta` | stable | jison | own (grid of columns) | 2,137 | 31 |
| ishikawa | `ishikawa`, `ishikawa-beta` | beta | jison | own (fishbone tree), drawn with roughjs | 1,015 | 1 |
| wardley | `wardley-beta` | beta | Langium | own (fixed axes, coordinates given) | 1,013 | 19 |
| railroad | `railroad-beta`, `railroad-ebnf-beta`, `railroad-abnf-beta`, `railroad-peg-beta` | beta | Langium (four grammars) | own (sequence, choice, repeat) | 885 | 14 |
| venn | `venn-beta` | beta | jison | `@upsetjs/venn.js` (MIT): circle placement by optimisation | 1,132 + 2,214 | 8 |
| eventmodeling | `eventmodeling` | stable | Langium | own (swimlanes on a timeline) | 702 | 12 |
| usecase | `usecase-beta` | beta | chevrotain | dagre (the unified renderer) | 3,991 | 24 |
| agentflow | `agentflow-beta` | beta | jison | dagre or ELK (the unified renderer) | 3,860 | 12 |
| swimlane | `swimlane-beta` | beta | own | own | 8,140 | 13 |

Beta types change syntax between mermaid releases. A port follows 12.2.0 exactly and moves only when `internal/mermaid` moves to a newer mermaid.js.

## Order

1. **C4 and block**: stable syntax, the most used in architecture documents, and parsers of a kind the port already has (jison).
2. **ishikawa, wardley, railroad**: small, own layouts, no new dependency.
3. **eventmodeling**: stable, small.
4. **venn**: needs a port of the circle placement of `venn.js` (MDS start and Nelder-Mead minimisation, circle intersection areas), about as large as the diagram itself.
5. **usecase, agentflow, swimlane**: the largest, beta, and least used.

Every type is its own commit (or pull request), shippable alone. The order changes when a user asks for a type.

## Design

Each type follows the pattern of the types already ported (`diagrams/radar`, `diagrams/kanban`):

- A package `internal/mermaid/diagrams/<type>`, with `func init() { diagram.Register("<id>", Render) }` and an import in `diagrams/diagrams.go`.
- The parser is a port of mermaid's: jison grammars through `diagrams/internal/jison`, Langium and chevrotain grammars written by hand on `diagrams/internal/lex`. Parse errors read like mermaid's.
- The renderer builds a `scene.Scene` with mermaid's geometry, class names, theme variables and configuration keys (`Section` in `diagram.order`). Text is measured with `internal/mermaid/text`.
- Graph layouts go through `render.Render` (the node and edge limits come with it). Own layouts are ported from mermaid's renderer.
- Detection is not touched: `diagram.order` already has mermaid's detectors, the bugs included (C4's alternation without a group matches `C4Container` anywhere in the text, as mermaid.js does).
- mermaid.js draws ishikawa with roughjs (a hand-drawn look). The port has no hand-drawn look: it draws the same shapes with plain lines, a difference the lab report records.

## Limits and threat model

The input is untrusted: a document may come from anyone, and a diagram is parsed and laid out at build time. The limits already in place apply to every new type: 64 KiB and 50,000 characters per diagram, 64 diagrams per document, 500 edges and 1,000 nodes in `render.Render`. A diagram cannot raise them.

| Threat | Mitigation |
| --- | --- |
| Deep nesting (C4 boundaries, block groups, railroad groups, ishikawa causes) overflows the Go stack. Go stops the process; `recover` cannot catch it. | A nesting limit of 100 in every recursive parser and layout, as for flowchart subgraphs (`TestLimits`), with an error. |
| Quadratic or worse work on many elements: C4 relations, venn regions (one per subset of the sets), wardley components. | A per-type limit on elements, set where the work grows faster than linear: venn at most 64 sets and intersections (every area of six sets is 63; venn.js's greedy start tries about n² points per set against all pairs, so 64 disjoint sets take 0.2 s), the others at 1,000 elements. Each limit has a `TestLimits` case that finishes in under 2 s. |
| Optimisation that does not converge (venn placement). | A fixed number of iterations, as `venn.js`. |
| Long lines in regular-expression lexer rules. | The jison `.*` line rules (M21) and `jison.Scan` for the others; `TestLimits` long-line cases. |
| Links and icons reaching the network (C4 `$link`, sprites; agentflow and usecase icons). | No fetch at render time. Links pass the URL check of `diagrams/internal/common` (`unsafeURL`: no `javascript:` or `data:`). Icons come only from the registered sets. |
| A panic on input the caller supplies. | Errors are returned, never panics; a fuzz test per parser. |

## Acceptance criteria

1. Every corpus diagram of the type renders without error, except those mermaid.js 12.2.0 also refuses.
2. `tools/mermaidlab` scores the type at 5% or less mean difference, or the spec records why not (a library mermaid uses with no Go counterpart, random layout).
3. The viewbox golden file (`testdata/viewboxes.json`) holds the type's corpus diagrams.
4. `TestLimits` has a case per limit above.
5. A fuzz test per parser runs for 30 s without a panic or a hang.
6. Package coverage is 80% or more.
7. The manual lists the type among those aldvs draws, with its limits; B-57 lists the types still missing.

## Not in scope

- Types added by mermaid.js after 12.2.0.
- zenuml, which is an external diagram and not in mermaid's core.
- Interaction (`click`, tooltips): the port draws static pictures, like the types already ported.

## Progress

| Type | Status | Lab (mean difference) | Notes |
| --- | --- | --- | --- |
| C4 | done | 0.6% to 2.4% over the 6 corpus diagrams | Elements are the unified renderer's shapes with mermaid's C4 label (`render.Node.Stereotype`); rows break at 800 px, headless Chrome's `screen.availWidth`; limits: 1,000 elements, boundaries and relations, boundaries nested 100 deep. |
| block | done | 0% to 1.9% over the 30 corpus diagrams | Grid laid out through `render.Options.Place` (layout.ts); new shapes `composite` and `block_arrow`; a label of spaces alone measures 0×0, as Chrome draws it; deviations: chained links are an error (mermaid.js draws an empty block and no link), `a:0` spans one column; limits: 1,000 blocks, spaces and links, blocks nested 100 deep. |
| ishikawa | done | 0.8% over the 1 corpus diagram (0% to 0.85% over 6 more cases) | Own layout (ishikawaRenderer.ts) drawn in the classic look; text boxes span the glyphs' ink (`text.Fonts.Ink`); the hand-drawn look (roughjs) is drawn with plain lines too; a diagram of comments alone draws nothing, as mermaid.js; text boxes with `dominant-baseline: middle` measured as Chrome (the baseline half an x-height below the point); limits: causes nested 100 deep (no element limit: the work is linear). |
| wardley | done | 0% (pixel-identical) over the 19 corpus diagrams | Fixed axes (wardleyRenderer.ts); the parser follows Langium's token order (keywords, then the terminals in the grammar's order, first match wins), so a name starting with a keyword or a strategy (`buyer`, `notes`) is a parse error as in mermaid.js; mermaid.js's draw removes its own style sheet, so only the attributes' colors apply; limits: 1,000 elements (a link looks its nodes up by label among all nodes). |
| railroad | done | 0% to 0.01% over the 14 corpus diagrams (all four grammars) | Four parsers on one Langium-style lexer (keywords longest first, each yielding to a terminal that matches more, then the terminals in the grammar's order); boxes measured as Chrome's getBBox of SVG text: the advance and the glyphs' ink, each glyph's outline box rounded out to whole pixels (`text.Fonts.Ink`), and blank once SVG has collapsed its spaces; limits: groups nested 100 deep (rules and terms cost linear work). |
| eventmodeling | done | 0% on the 8 corpus diagrams without data, 1.6% to 2.2% on the 4 with data (the browser's own monospace font against Noto Sans Mono) | The parser shares the Langium lexer of railroad (`diagrams/internal/langium`), with the grammar's terminals in its order: `title` and `accTitle` at the start of a line lex as names, so mermaid.js rejects them, and so does the port; boxes sized as mermaid.js sizes them, by measuring the label's HTML markup as SVG text (a third of it when the frame has data), with `text.Fonts.Ink`, whose advance is now rounded to 1/64 px as Chrome's getBBox gives it; the label drawn as the browser lays out the foreignObject (name centred, data in a monospace block, clipped to the box); namespaced frames each open a lane, as in mermaid.js; limits: 1,000 frames. The lab now gives HTML labels the page's normal line height (`#stage foreignObject`), which `line-height: 0` on the stage had collapsed. |
| venn | done | 0% on 6 of the 8 corpus diagrams, 0.1% at most on the 2 with text nodes (sub-pixel glyph placement in their HTML labels) | A lazy hand-written lexer and parser for venn.jison (its indent mode follows the parser's reductions); venn.js and the fmin it bundles ported step by step (object key order, stable sorts); its constrained MDS start, which uses `Math.random`, takes a seeded generator. Iterative minimisation magnifies last-bit differences, so `Math.acos`, `atan2`, `sin` and `cos` come from the new `jsmath` package, correctly rounded as Chrome 159 computes them (node's fdlibm and Go's `math` differ in the last bit in 2% to 30% of cases); with it the circles and text centres equal venn.js's to the bit. mermaid.js lays out all the sets a second time for the text nodes, so its errors (no set at all) are the port's too. The hand-drawn look is drawn as the classic one. Limits: 64 sets and intersections. Mindmap's cose start uses sin and cos too, but `jsmath` changed none of its lab results. |
