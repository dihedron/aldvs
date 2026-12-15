#
# check is the default target: the lint and the tests, as CI runs them
#
.DEFAULT_GOAL := check

# GOLANGCI_LINT_VERSION is the golangci-lint the lint target expects: the one
# the CI workflow runs
GOLANGCI_LINT_VERSION := 2.14

.PHONY: lint
lint: ## check that the code is clean (gofmt, go vet, golangci-lint)
	@echo "Checking the code..."
	@unformatted="$$(gofmt -l .)"; \
		if [ -n "$$unformatted" ]; then echo "not formatted with gofmt (run gofmt -w):" >&2; echo "$$unformatted" >&2; exit 1; fi
	@go vet ./...
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint is not installed: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCI_LINT_VERSION).0" >&2; exit 1; }
	@golangci-lint version 2>/dev/null | grep -q "version $(GOLANGCI_LINT_VERSION)\." || echo "warning: golangci-lint is not v$(GOLANGCI_LINT_VERSION), which CI runs: its findings may differ" >&2
	@golangci-lint run ./...

.PHONY: build
build: ## compile every package and write the program to dist/aldvs
	@go build ./...
	@mkdir -p dist
	@go build -o dist/aldvs ./cmd/aldvs
	@echo "dist/aldvs"

.PHONY: sample
sample: build ## convert testdata/example/book.adoc to testdata/example/book.pdf (testdata/example/book-ua.pdf is the PDF/UA one)
	@dist/aldvs theme pack --force -d dist/themes testdata/example/theme >/dev/null
	@dist/aldvs document compile -f pdf --theme-dir dist/themes --theme example -o testdata/example/book.pdf testdata/example/book.adoc
	@dist/aldvs document compile -f pdf --theme-dir dist/themes --theme example -O pdfua=1 -o testdata/example/book-ua.pdf testdata/example/book.adoc
	@echo "testdata/example/book.pdf testdata/example/book-ua.pdf"

# the remote index of the oreilly theme (a second copy of the showcase book is set with it)
OREILLY_THEMES ?= https://raw.githubusercontent.com/dihedron/aldvs-themes/main/themes.json

# showcase writes under build/, never dist/: GoReleaser refuses to start when dist/ is not empty
.PHONY: showcase
showcase: ## set the book also with the oreilly@1.1.0 theme of dihedron/aldvs-themes (fetched over HTTPS; skipped with a warning when the fetch fails) into build/pdf/aldvs-showcase-book-oreilly.pdf, set the book, the article and the right to left (Arabic) article of testdata/example into build/pdf/aldvs-showcase-{book,article,article-rtl}[-ua].pdf and the article with an outlined DRAFT behind it (theme-draft) into build/pdf/aldvs-showcase-article-draft.pdf and the same as Word files into build/docx as pages into build/html and as books into build/epub (the release uploads the PDFs)
	@mkdir -p build/pdf build/themes
	@go build -o build/aldvs ./cmd/aldvs
	@build/aldvs theme pack --force -d build/themes testdata/example/theme >/dev/null
	@build/aldvs theme pack --force -d build/themes testdata/example/theme-draft >/dev/null
	@for d in book article; do \
		build/aldvs document compile -f pdf --theme-dir build/themes --theme example -o build/pdf/aldvs-showcase-$$d.pdf testdata/example/$$d.adoc && \
		build/aldvs document compile -f pdf --theme-dir build/themes --theme example -O pdfua=1 -o build/pdf/aldvs-showcase-$$d-ua.pdf testdata/example/$$d.adoc || exit 1; \
	done
	@# a header entry of the document wins over -a, so the copy is made without :numbered: (the theme writes CHAPTER n above each chapter); -q hides the warnings about the colours of the example theme, which oreilly does not have
	@src=testdata/example/book-oreilly.adoc; sed '/^:numbered:$$/d' testdata/example/book.adoc >$$src && \
		{ build/aldvs document compile -q -f pdf --theme-dir $(OREILLY_THEMES) --theme oreilly@1.1.0 -o build/pdf/aldvs-showcase-book-oreilly.pdf $$src || echo "warning: the oreilly showcase book is skipped (is $(OREILLY_THEMES) reachable?)" >&2; }; rm -f $$src
	@build/aldvs document compile -f pdf --theme-dir build/themes --theme draft -o build/pdf/aldvs-showcase-article-draft.pdf testdata/example/article.adoc
	@build/aldvs document compile -f pdf --theme-dir build/themes --theme example --lang-dir testdata/example/lang -o build/pdf/aldvs-showcase-article-rtl.pdf testdata/example/article-rtl.adoc
	@build/aldvs document compile -f pdf --theme-dir build/themes --theme example --lang-dir testdata/example/lang -O pdfua=1 -o build/pdf/aldvs-showcase-article-rtl-ua.pdf testdata/example/article-rtl.adoc
	@mkdir -p build/docx
	@for d in book article article-rtl; do \
		build/aldvs document compile -f docx --theme-dir build/themes --theme example --lang-dir testdata/example/lang -o build/docx/aldvs-showcase-$$d.docx testdata/example/$$d.adoc || exit 1; \
	done
	@mkdir -p build/html
	@for d in book article article-rtl; do \
		build/aldvs document compile -f html5 -a data-uri --theme-dir build/themes --theme example --lang-dir testdata/example/lang -o build/html/aldvs-showcase-$$d.html testdata/example/$$d.adoc || exit 1; \
	done
	@mkdir -p build/epub
	@for d in book article article-rtl; do \
		build/aldvs document compile -f epub --theme-dir build/themes --theme example --lang-dir testdata/example/lang -o build/epub/aldvs-showcase-$$d.epub testdata/example/$$d.adoc || exit 1; \
	done
	@echo build/pdf/aldvs-showcase-*.pdf build/docx/aldvs-showcase-*.docx build/html/aldvs-showcase-*.html build/epub/aldvs-showcase-*.epub

.PHONY: docx-xsd
docx-xsd: ## check the Word files of build/docx (run `make showcase` first) against the ECMA-376 schema; needs python3 and lxml, a stop-gap until the check is in Go
	@python3 tools/xsdcheck/check.py build/docx/*.docx

.PHONY: manual
manual: ## set the manual in its Aldine theme into build/pdf/aldvs-manual.pdf (fetches the Cardo font, checked, into build/cache)
	@mkdir -p build/pdf build/manual-src/images
	@go build -o build/aldvs ./cmd/aldvs
	@sh docs/manual/build-theme.sh
	@cp docs/manual/aldvs.adoc build/manual-src/ && cp -R docs/manual/theme build/manual-src/ && cp docs/common/artwork/logo.svg build/manual-src/images/logo.svg
	@build/aldvs document compile -f pdf --theme-dir build/themes --theme aldvs-manual -o build/pdf/aldvs-manual.pdf build/manual-src/aldvs.adoc

.PHONY: test
test: ## run the tests with the race detector
	@go test -race -count=1 ./...

.PHONY: check
check: lint test ## lint and test: run before every commit

.PHONY: cover
cover: ## run the tests and write coverage.txt
	@go test -race -count=1 -coverprofile=coverage.txt ./...

.PHONY: clean
clean: ## remove build output and coverage files
	@rm -rf dist build coverage.txt coverage.html

.PHONY: patterns
patterns: ## write dist/aldvs-patterns.tar.gz: the hyphenation pattern sets, each with its licence
	@mkdir -p dist
	@tar --exclude='*.go' -czf dist/aldvs-patterns.tar.gz patterns
	@echo "dist/aldvs-patterns.tar.gz"

# FUZZTIME is how long make fuzz runs each fuzz target
FUZZTIME ?= 30s

.PHONY: fuzz
fuzz: ## run every fuzz target for FUZZTIME each (default 30s); go test runs their seeds anyway
	@for pkg in $$(go list ./...); do \
		for target in $$(go test -list '^Fuzz' "$$pkg" | grep '^Fuzz'); do \
			echo "$$pkg $$target"; \
			go test "$$pkg" -run '^$$' -fuzz "^$$target$$" -fuzztime $(FUZZTIME) || exit 1; \
		done; \
	done

# CONTAINER runs the secret scanners; podman works as well
CONTAINER ?= docker

# the scanners run at their latest release; CI pins its versions
# (.github/workflows/ci.yml), and "make scanners" shows when they fall behind:
# versions that differ disagree on findings
GITLEAKS_IMAGE := zricethezav/gitleaks:latest
TRUFFLEHOG_IMAGE := ghcr.io/trufflesecurity/trufflehog:latest

.PHONY: scanners
scanners: ## pull the latest secret scanners and compare their versions with CI's pins (run before every commit)
	@$(CONTAINER) pull -q $(GITLEAKS_IMAGE) >/dev/null
	@$(CONTAINER) pull -q $(TRUFFLEHOG_IMAGE) >/dev/null
	@echo "gitleaks:   latest $$($(CONTAINER) run --rm $(GITLEAKS_IMAGE) version | tr -d v), CI $$(sed -n 's/.*GITLEAKS_VERSION: *//p' .github/workflows/ci.yml)"
	@echo "TruffleHog: latest $$($(CONTAINER) run --rm $(TRUFFLEHOG_IMAGE) --version 2>&1 | awk '{print $$2}'), CI $$(sed -n 's/.*trufflehog@.*# *v//p' .github/workflows/ci.yml)"

.PHONY: secrets
secrets: scanners ## scan the history and the working tree for secrets with gitleaks and TruffleHog, as CI does (run before every commit)
	@echo "gitleaks: history..."
	@$(CONTAINER) run --rm -v "$(CURDIR)":/repo:ro $(GITLEAKS_IMAGE) git /repo --config /repo/.gitleaks.toml --no-banner --redact
	@echo "gitleaks: working tree..."
	@$(CONTAINER) run --rm -v "$(CURDIR)":/repo:ro $(GITLEAKS_IMAGE) dir /repo --config /repo/.gitleaks.toml --no-banner --redact
	@echo "TruffleHog: history..."
	@$(CONTAINER) run --rm -v "$(CURDIR)":/repo:ro $(TRUFFLEHOG_IMAGE) git file:///repo --results=verified,unknown --fail --no-update
	@echo "TruffleHog: working tree..."
	@$(CONTAINER) run --rm -v "$(CURDIR)":/repo:ro $(TRUFFLEHOG_IMAGE) filesystem /repo --exclude-paths=/repo/.trufflehog-exclude --results=verified,unknown --fail --no-update

# ACCEPTED_VULNS are the module-level findings that do not fail "make vuln":
# each is explained under "Known Vulnerabilities" in the README
ACCEPTED_VULNS :=

# govulncheck runs through "go run" so that it is always built with the
# current toolchain (a binary built with an older Go cannot read newer sources);
# "-scan module" flags every vulnerable module in go.mod, called or not, as
# CI's dependency review does. The symbol scan accepts nothing: a finding there
# means the code reaches the vulnerability.
.PHONY: vuln
vuln: ## check go.mod and the code for known vulnerabilities with govulncheck; only ACCEPTED_VULNS may be reported (run before every commit)
	@# both always run: a finding in one must not hide the other
	@set -o pipefail; rc=0; \
	found="$$(go run golang.org/x/vuln/cmd/govulncheck@latest -scan module -format json | jq -r 'select(.finding) | .finding.osv' | sort -u)" || { echo "the module scan failed" >&2; rc=1; }; \
	for id in $$found; do \
		case " $(ACCEPTED_VULNS) " in \
			*" $$id "*) echo "accepted: $$id" ;; \
			*) echo "NOT accepted: $$id (https://pkg.go.dev/vuln/$$id)" >&2; rc=1 ;; \
		esac; \
	done; \
	for id in $(ACCEPTED_VULNS); do \
		case " "$$(echo $$found)" " in \
			*" $$id "*) ;; \
			*) echo "$$id is no longer reported: remove it from ACCEPTED_VULNS and the README" >&2 ;; \
		esac; \
	done; \
	go run golang.org/x/vuln/cmd/govulncheck@latest ./... || rc=1; \
	exit $$rc

.PHONY: snapshot
snapshot: signing-check lint go-snapshot ## build the archives and the rpm, deb and apk packages for Linux, Windows and macOS into dist/ (signed if GPG_FINGERPRINT and GPG_KEY_FILE are set)

.PHONY: release
release: signing-check lint ## build a release version (requires a valid tag and the packaging key) and publish it
	@test -n "$(GPG_FINGERPRINT)" || { echo "a release must be signed: set GPG_FINGERPRINT and GPG_KEY_FILE" >&2; exit 1; }
	@$(MAKE) --no-print-directory go-release

# signing-check: the packaging key signs the checksums file through gpg
# (GPG_FINGERPRINT) and the packages through nfpm (GPG_KEY_FILE, its armored
# private key): both or neither, so that no build is half signed
.PHONY: signing-check
signing-check:
	@if [ -n "$(GPG_FINGERPRINT)" ] && [ ! -r "$(GPG_KEY_FILE)" ]; then echo "GPG_FINGERPRINT is set but GPG_KEY_FILE is not a readable key file" >&2; exit 1; fi
	@if [ -z "$(GPG_FINGERPRINT)" ] && [ -n "$(GPG_KEY_FILE)" ]; then echo "GPG_KEY_FILE is set but GPG_FINGERPRINT is not" >&2; exit 1; fi
