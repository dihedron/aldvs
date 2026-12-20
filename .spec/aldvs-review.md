# aldvs audit and fixes

Scope covers CLI and library use by authors and CI jobs compiling books and batches.
The original review passed 99 packages and reproduced findings 1–5.
It did not cover every Go file, long load tests, release installers or external PDF and EPUB validation.

## Must fix

1. **Source overwrite** (internal/command/document/document.go). An explicit output equal to the input replaced AsciiDoc with HTML. Protect every input, including aliases.
2. **Batch collisions** (internal/command/document/document.go). Two intro.adoc files in different directories produced one output in a shared directory. Reject duplicate destinations before rendering.
3. **Partial publication** (pkg/render/host.go). A failed HTML rename left an existing stylesheet replaced. Check destinations and undo earlier replacements on failure.
4. **Unstable attributes** (internal/command/document/document.go and pkg/asciidoc/parser/parser.go). The same mixed-case flags yielded One four times and Two 26 times. Apply flags in order.
5. **Missing stdout assets** (internal/command/document/document.go). HTML referenced aldvs.css after its temporary directory disappeared. Reject extra generated files before writing stdout.

## Should fix

6. **Image output failures** (pkg/render/html/image.go). Failed writes only warned and close errors disappeared. Fail the conversion on output errors.
7. **Output regression tests** (document_test.go and host_test.go). Existing tests missed findings 1–3. Assert that failures preserve original files.
8. **EPUB title lookup** (pkg/render/epub/epub.go). Searching headings for each chapter took 500,500 checks for 1,000 chapters with one heading each. Index the first title by file.
9. **Output tracking** (pkg/render/host.go). Checking 5,000 distinct files required 12,497,500 name comparisons. Index names while keeping publication order.

## Nice to have

10. **Stdout memory** (internal/command/document/document.go). Reading a 200 MiB result allocated another 200 MiB. Stream the completed file.
11. **EPUB math map** (pkg/render/epub/epub.go). Each chapter flag was read only once. Test the body directly.
12. **Repeated option validation** (internal/command/document/document.go). A malformed option could trigger parsing of every input. Validate once before the batch.

## Changes and checks
1. Plan primary destinations before rendering and compare existing files with os.SameFile. The CLI tests pass. Finding 7 adds preservation checks.
2. Compare absolute output paths after resolving existing parent directories. Reject collisions before writing. Finding 7 tests two inputs sharing a filename.
3. Check destinations and keep temporary hard links for earlier replacements. Restore them or remove new files on failure. Finding 7 forces a late rename error. This requires hard-link support for earlier existing files. It does not provide crash recovery or isolation from concurrent writers.
4. Normalize names before insertion and clear the opposite operation. Test mixed case, unset and reassignment.
5. Inspect the private output directory before writing stdout. A linked stylesheet now produces a clear error and zero stdout bytes.
6. Propagate image creation, write and close failures through the existing renderer error. Inject write and close errors in tests. Missing source images still warn.
7. Add preservation tests for direct and hard-linked inputs, duplicate batch outputs, conflicting directories and missing staged files. Check rollback of new files and cleanup of backups.
8. Record the first heading per file once and preserve the book title fallback. Test both chapter titles with a subsection in the first.
9. Track names in a map under the host lock. Test duplicate rejection and reuse after both abort and commit.
10. Use io.Copy from the completed file and return copy and close errors. Existing stdin and stdout conversion tests pass.
11. Remove the per-chapter boolean map. The EPUB package test checks the MathML property.
12. Parse name=value flags before opening inputs. Clone options per request for independent output names. A batch of missing files now reports the malformed option first.
