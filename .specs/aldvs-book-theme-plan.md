# Book theme features: implementation plan

Spec: `aldvs-book-theme.md`. One branch (`book-theme`), one commit per chunk, `go test ./...` and `make secrets vuln` green before each commit. Each chunk: tests first, then code, then docs (`aldvs-themes.md`, manual, `theme init` template).

| Chunk | Feature | Touches | Size |
|---|---|---|---|
| 1 | F1 padding for code and sidebar | `theme.go` (keys, validate), `boxes.go`, code block builder, `pkg/theme` key list for `check`, default theme | small |
| 2 | F2 table rules and caption keys | `theme.go`, `tables.go` | medium |
| 3 | F3 per-chapter numbering | `numbering.go`, `labels.go`, `build.go` | medium |
| 4 | F4 first-page switch and chapter tokens | `running.go`, `theme.go` | medium |
| 5 | F5 mirrored margins, F6 front matter folios | `theme.go` (page), `layout.go`, `running.go`, `build.go` | large |
| 6 | F7 chapter opener | `build.go` (heading), `theme.go` | large |
| 7 | F8 icons, F9 index check (if kept) | to be decided | open |
| 8 | `oreilly` v1.1.0 in `aldvs-themes`, compare with the book | other repo | small |

Order: smallest and independent first (1, 2, 3), then the running and page work (4, 5), then the opener (6) that depends on 3, 4 and 5. A chunk can ship alone as a release.

Overnight (rule 14): none needed; a fuzz run of 10 minutes on the theme loader in chunk 5.
