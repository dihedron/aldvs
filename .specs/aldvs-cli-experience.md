# aldvs: what the command line shows while it converts

- **Document version:** `0.1.0`
- **Status:** Built (the page count and the Windows escape codes too), except what the backlog (B-41) lists. It belongs with B-36 (revise the command line): the names of the options are decided there, this spec decides what the user sees.
- **Module:** `github.com/dihedron/aldvs`

## 1. What exists

`aldvs document convert` prints nothing on success and, on a problem, one line per diagnostic in the form `book.adoc:83:192: warning: pdf.override: ...`. Time measured on the showcases (the example theme, this machine, three runs each, the same every time):

| Document | Pages | Time | Memory |
| :--- | ---: | ---: | ---: |
| `book.adoc` | 35 | 0.42 s | 190 MB |
| `article.adoc` | 3 | 0.10 s | 65 MB |

A conversion is short. Everything below is shaped by that: a spinner that appears at 0.1 s is on the screen for a quarter of a second.

## 2. The rules

1. **Everything goes to standard error.** Standard output carries the converted file when `-o -` is given or when the input is `-` without `-o`. A progress line on standard output would be part of the PDF.
2. **A terminal is a character device** on standard error, `TERM` is not `dumb`, and `--progress` is not `never`. Only then: colour, the spinner, the bar. Otherwise (a pipe, a file, a CI log) the lines are the same words, in plain text, one line each, with no colour and no redraw.
3. **Nothing is drawn for the first 200 ms.** A conversion that ends sooner shows only its lines of text, so that the article is not a flash of spinner. The threshold is a constant.
4. **No colour when `NO_COLOR` is set.** The signs (`✓`, `✗`, `!`) still carry the meaning.
5. **`-q`, `--quiet`** shows errors only. **`-v`, `--verbose`** adds the information diagnostics (`pdf.overfull`, `pdf.unsupported`), the diagnostic codes, and the timing of each phase. **`--progress=auto|always|never`** forces rule 2 (`auto` is the default).

## 3. What it shows

```text
✓ loaded theme default
✓ loaded theme example
✗ theme broken: not a theme pack: missing theme.yaml
⠹ book.adoc  ████████████░░░░░░░░  58%
! book.adoc, line 83 - the attribute color="brand" is ignored: it is not a colour
! book.adoc, line 97 - the image "cover.jpg" is left out: no such file
✓ book.adoc → build/docs/book.pdf  35 pages, 0.4 s
```

- **Themes first.** One line for each theme pack that is loaded: the built-in theme, the one named by `--theme` and the ones it inherits, not every pack in `--theme-dir`. `✓` is green, `✗` is red; a failed theme ends the run unless it is not the selected one. The sign is a character the terminal may not have: when the locale is not UTF-8 the signs are `V`, `X` and `!`, and the spinner is `|/-\`. Open: the owner wrote `V:`; confirm that `✓` is meant.
- **One live line** while a file is converted: the spinner, the file name, the bar and the percentage. It is redrawn at most ten times a second, in place (`\r` and clear to end of line).
- **A warning** is a yellow `!`, the file, the line and the reason, on a line of its own that stays: the live line is cleared, the warning is printed, the live line is drawn again below it. A diagnostic without a position is `! book.adoc - reason`; one without a file is `! reason`.
- **A result line** for each file, with the pages and the time, `✓` green or `✗` red with the error.
- **With several files** the files are done one after another, each with its live line and result line; the last line is the count, `2 documents converted, 1 failed`.
- **Exit status** is not changed: 0, or non-zero when a document failed.

In a pipe or a log, the same lines without the live line, and each warning in the form that editors and CI problem matchers read today: `book.adoc:83:192: warning: pdf.override: ...`. The short form is for people at a terminal; the machine form stays for the tools. `-v` on a terminal adds the code, `! book.adoc, line 83 - [pdf.override] ...`.

## 4. The bar, and what it measures

A conversion has no byte count to run a bar on: the input is read whole (at most 64 MiB), parsed in milliseconds, then built block by block, and the table of contents can ask for a second and a third pass. What is known is the number of top-level blocks of the document after the parse. So:

- **Reading and parsing** (the phase with an unknown length when the input is a pipe): a **marquee**, a short block moving in the bar; for a file on disk, the phase is too short to draw.
- **Building**: a **bar**, the blocks built of the blocks of the document, per pass. In a second pass it restarts, and the live line says `pass 2`.
- **Writing** the file: the bar stays at 100 %.

So for a file on disk and for standard input the bar is the same, after the parse; the marquee shows while standard input is read, because there its length is not known until the end of the stream. This differs from the request that files of known size get a bar and files of unknown size a marquee for the whole run; the whole run of a file is blocks, which are known, so the bar is true for both. Open: confirm.

## 5. The spinner

The spinner of `netcheck` (`internal/spinner`) is the model: a rune sequence (`⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏`), one rune per tick. It cannot be taken as it is:

| In `netcheck` | In aldvs |
| :--- | :--- |
| writes to standard output | writes to standard error (rule 1) |
| ticks every 100 ms whatever speed is asked for (the `WithSpeed` option is not used) | one speed, used |
| draws on any output, a pipe included | draws on a terminal only (rule 2) |
| hides the cursor and does not show it again when the program is interrupted | shows the cursor again on exit, on an error, and on `SIGINT` and `SIGTERM` |
| prints a tick even for a job that is over before the next tick | draws nothing for 200 ms (rule 3) |

It is a few dozen lines; it is written again in `internal/cli/ui` and `netcheck` is not a dependency.

## 6. Where it goes in the code

| Where | Change |
| :--- | :--- |
| `internal/cli/ui` (new) | the writer: terminal test, colour, the live line, warnings above it, one mutex, the 200 ms and ten-per-second limits; plain mode for rule 2 |
| `pkg/render` | an optional interface the host may have, `Progress{ Begin(total int); Step(done int); Phase(name string) }`; the diagnostics already go through `Host.Report` and are routed to the writer |
| `pkg/render/pdf` | `Begin` after the parse with the number of blocks, `Step` in `build`, `Phase` for the passes |
| `internal/command/document` | the theme lines, the result line, `-q`, `-v`, `--progress` |
| tests | the writer with a buffer and a fake clock: plain mode golden, terminal mode with the escape codes; a conversion with a pipe on standard error has no escape code; standard output is byte-identical to a run without the interface |

The renderer knows nothing of a terminal: it reports blocks. A library user who has no host that implements `Progress` loses nothing.

## 7. Not decided

- The glyphs (section 3) and the wording of the lines.
- The bar for standard input (section 4).
- Windows: a console needs its virtual-terminal mode switched on before it reads the escape codes. `golang.org/x/sys` is already in `go.mod` as an indirect dependency; the CI has a Windows job to test it.
- Whether `-q` and `-v` are the names after B-36.
