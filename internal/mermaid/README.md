# mermaid

aldvs's copy of [mermaid-go](https://github.com/f1sherb0y/mermaid-go) v0.1.0 (MIT, see `LICENSE`, `NOTICE.md` and
`LICENSES/`), maintained here with changes of its own: `.specs/aldvs-mermaid.md` lists them. It renders
[Mermaid](https://mermaid.js.org) diagrams in pure Go, as mermaid.js 12.2.0 draws them on mermaid.live, to a drawing
or to SVG; the PDF renderer draws that SVG (`pkg/render/pdf/mermaid.go`).

```go
s, err := mermaid.Render(src, mermaid.Options{Fonts: fonts}) // fonts: text.Fonts with the families the theme names
svg := s.SVG()
```

| Type | Notes |
|---|---|
| flowchart, class, state, ER, requirement | mermaid's unified renderer; layout ELK (via elk-go) or `layout: dagre` |
| sequence | the neo and classic looks |
| architecture (`architecture-beta`) | fcose, plus a grid layout when it is clearly better |
| gantt, xychart, journey, gitGraph, pie, quadrant, radar, sankey, packet, timeline, treemap, treeView, cynefin, mindmap, kanban, info | |
| block, C4, ishikawa, wardley, railroad, eventmodeling | |
| venn (`venn-beta`) | venn.js's layout, with `jsmath` for Chrome's correctly rounded trigonometry |

Not drawn: usecase, swimlane and agentflow, which are reported as not supported. Clicks, links, tooltips, accessibility text and KaTeX are parsed and dropped.

The tests render the corpus in `testdata/corpus` with aldvs's Noto Sans (`diagrams/internal/datatest.Fonts`) and
compare the parsers' data with mermaid's own dumps where these are beside the sources. `FuzzRender` (in
`render_test.go`) checks that any source is drawn or refused in time, without a panic.
