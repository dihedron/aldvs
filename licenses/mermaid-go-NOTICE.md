# Notices

This is the notice file of mermaid-go v0.1.0 (https://github.com/f1sherb0y/mermaid-go), which aldvs has copied into `internal/mermaid` and maintains with changes of its own (`.specs/aldvs-mermaid.md`). The licence texts it names are next to this file, each with the prefix `mermaid-go-` (`LICENSES/d3.txt` is `mermaid-go-d3.txt`); its `LICENSE` is `mermaid-go-MIT.txt`.

mermaid-go is MIT licensed (see [LICENSE](LICENSE)). It is a Go port of parts of the projects below; their copyright
notices and licenses apply to the code ported from them and are kept next to this file.

| Project | Used for | License | Copyright |
|---|---|---|---|
| [mermaid](https://github.com/mermaid-js/mermaid) 12.2.0 | parsers, renderers, themes, styles, config schema, built-in icons; the examples in `testdata/corpus` come from its docs | MIT | Knut Sveidqvist ([text](mermaid-go-mermaid.txt)) |
| [dagre-d3-es](https://github.com/tbo47/dagre-es) 7.0.14 (dagre, graphlib) | `dagre`, `graph` | MIT | Chris Pettitt and contributors ([text](mermaid-go-dagre-d3-es.txt)) |
| [cytoscape-fcose](https://github.com/iVis-at-Bilkent/cytoscape.js-fcose) 2.2.0, [cose-base](https://github.com/iVis-at-Bilkent/cose-base) 2.2.0, [layout-base](https://github.com/iVis-at-Bilkent/layout-base) 2.0.1 | `fcose` (architecture layout) | MIT | iVis@Bilkent ([fcose](mermaid-go-cytoscape-fcose.txt), [cose-base](mermaid-go-cose-base.txt), [layout-base](mermaid-go-layout-base.txt)) |
| [cytoscape-cose-bilkent](https://github.com/cytoscape/cytoscape.js-cose-bilkent) | `diagrams/mindmap` (not registered yet) | MIT | iVis@Bilkent |
| [d3](https://github.com/d3/d3) (d3-format, d3-scale, d3-time, d3-time-format, d3-hierarchy) | `diagrams/internal/d3` | ISC | Mike Bostock ([text](mermaid-go-d3.txt)) |
| [d3-sankey](https://github.com/d3/d3-sankey) 0.12.3 | `diagrams/sankey` | BSD-3-Clause | Mike Bostock ([text](mermaid-go-d3-sankey.txt)) |
| [khroma](https://github.com/fabiospampinato/khroma) 2.1 | `color` | MIT | Fabio Spampinato, Andrew Maney ([text](mermaid-go-khroma.txt)) |
| [@upsetjs/venn.js](https://github.com/upsetjs/venn.js) 2.0.0 | `diagrams/venn` (circle layout) | MIT | Ben Frederickson, Samuel Gratzl ([text](mermaid-go-venn.js.txt)) |
| [fmin](https://github.com/benfred/fmin) 0.0.4, as venn.js bundles it | `diagrams/venn` (Nelder-Mead, conjugate gradient) | BSD-3-Clause | Ben Frederickson ([text](mermaid-go-fmin.txt)) |

## Text shaping

mermaid-go v0.1.0 carried a patched copy of go-text/typesetting 0.3.5 to measure text. aldvs measures with its own
shaper (`pkg/text/textshape`) instead; the line breaking of that copy (its `segmenter`, Unlicense OR BSD-3-Clause, go-text
authors) is now `pkg/text/linebreak` in aldvs (`.specs/aldvs-mermaid-text.md`).

## Dependencies

- [d2lang/elk-go](https://github.com/d2lang/elk-go) (EPL-2.0): the ELK layout for flowchart, class, state, ER and
  requirement diagrams.
- go.yaml.in/yaml/v3 (MIT and Apache-2.0).

No font is included. To look like mermaid.live, use Recursive (SIL OFL 1.1; `tools/fonts.py` makes the instance
mermaid.live shows).
