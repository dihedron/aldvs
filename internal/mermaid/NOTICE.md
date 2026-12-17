# Notices

mermaid-go is MIT licensed (see [LICENSE](LICENSE)). It is a Go port of parts of the projects below; their copyright
notices and licenses apply to the code ported from them and are kept in [LICENSES/](LICENSES).

| Project | Used for | License | Copyright |
|---|---|---|---|
| [mermaid](https://github.com/mermaid-js/mermaid) 12.2.0 | parsers, renderers, themes, styles, config schema, built-in icons; the examples in `testdata/corpus` come from its docs | MIT | Knut Sveidqvist ([text](LICENSES/mermaid.txt)) |
| [dagre-d3-es](https://github.com/tbo47/dagre-es) 7.0.14 (dagre, graphlib) | `dagre`, `graph` | MIT | Chris Pettitt and contributors ([text](LICENSES/dagre-d3-es.txt)) |
| [cytoscape-fcose](https://github.com/iVis-at-Bilkent/cytoscape.js-fcose) 2.2.0, [cose-base](https://github.com/iVis-at-Bilkent/cose-base) 2.2.0, [layout-base](https://github.com/iVis-at-Bilkent/layout-base) 2.0.1 | `fcose` (architecture layout) | MIT | iVis@Bilkent ([fcose](LICENSES/cytoscape-fcose.txt), [cose-base](LICENSES/cose-base.txt), [layout-base](LICENSES/layout-base.txt)) |
| [cytoscape-cose-bilkent](https://github.com/cytoscape/cytoscape.js-cose-bilkent) | `diagrams/mindmap` | MIT | iVis@Bilkent |
| [d3](https://github.com/d3/d3) (d3-format, d3-scale, d3-time, d3-time-format, d3-hierarchy) | `diagrams/internal/d3` | ISC | Mike Bostock ([text](LICENSES/d3.txt)) |
| [d3-sankey](https://github.com/d3/d3-sankey) 0.12.3 | `diagrams/sankey` | BSD-3-Clause | Mike Bostock ([text](LICENSES/d3-sankey.txt)) |
| [khroma](https://github.com/fabiospampinato/khroma) 2.1 | `color` | MIT | Fabio Spampinato, Andrew Maney ([text](LICENSES/khroma.txt)) |
| [@upsetjs/venn.js](https://github.com/upsetjs/venn.js) 2.0.0 | `diagrams/venn` (circle layout) | MIT | Ben Frederickson, Samuel Gratzl ([text](LICENSES/venn.js.txt)) |
| [fmin](https://github.com/benfred/fmin) 0.0.4, as venn.js bundles it | `diagrams/venn` (Nelder-Mead, conjugate gradient) | BSD-3-Clause | Ben Frederickson ([text](LICENSES/fmin.txt)) |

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
