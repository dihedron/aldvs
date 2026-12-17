# tools/mermaidlab

Compares the diagrams `internal/mermaid` draws with those mermaid.js 12.2.0 draws in headless Chrome, over every `.mmd` file under the given directories (default: `internal/mermaid`, whose test data holds about 600 distinct diagrams).

```sh
cd tools/mermaidlab && npm install --ignore-scripts
node lab.mjs [--out DIR] [--filter REGEX] [--chrome PATH] [DIR...]
```

The report, `build/mermaidlab/report.html` by default, gives per diagram kind how many diagrams both sides draw and their mean score, then every diagram worst first: both drawings, their differences in red, the sizes, the words only one side draws, and the errors. `results.json` holds the same for scripts, so two runs can be compared; `js/` and `go/` hold both sides' SVG files, numbered as in `files.txt`.

- Both sides measure and draw text with Noto Sans, which answers to the names the Mermaid themes and C4 use (`trebuchet ms`, `verdana`, `arial`, `open sans`), as aldvs does; mermaid.live draws with whatever the browser has, so it looks different there.
- The score is the larger of the share of inked 4x4 blocks that differ, both drawn at mermaid.js's width, and the relative difference of the view boxes.
- Chrome may fetch nothing but the lab's own server on 127.0.0.1. The system Chrome is used (`/usr/bin/google-chrome`, or `CHROME` or `--chrome`).
- A gantt's "today" line depends on the day it is drawn.

It is a measure, not a test. See `.specs/aldvs-mermaid.md`, "Lab".
