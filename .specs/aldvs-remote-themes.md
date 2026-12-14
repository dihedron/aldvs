# Remote Themes over HTTP(S) (`B-51`)

- **Status:** Implemented and reviewed (2026-12-14).
- **Backlog item:** `B-51` (`.specs/aldvs-backlog.md`)
- **Related specs:** `.specs/aldvs-themes.md`, `.specs/aldvs-cli-experience.md`
- **Module:** `github.com/dihedron/aldvs`

---

## 1. Goals

1. Let `--theme-dir` accept an HTTP(S) address pointing to a remote theme repository described by a `themes.json` index file, while keeping local directory behaviour unchanged.
2. Identify every remote theme pack by its exact `name`, `version`, download `url`, and `sha256` checksum declared in `themes.json`.
3. Enforce single-repository closure for inheritance: when a remote theme extends another theme (other than built-in `default`), the parent MUST be present in the same `themes.json` file; never fall back to local files.
4. Keep the renderer and `pkg/render` library 100% network-free: the CLI resolves, verifies, and caches remote packs and passes plain `[]render.ThemePack` bytes into `render.Request`.
5. Provide CLI commands to inspect remote/local theme directories (`aldvs theme list`) and manage `themes.json` repositories (`aldvs theme index init|build|add|remove|list|check`).
6. Keep builds fast, safe, and reproducible via content-addressed local caching, strict checksum and manifest verification, and bounded network/archive limits.

### Non-goals

- Allowing an AsciiDoc document (via attributes such as `:pdf-theme:` or `:pdf-themesdir:`) to select or trigger remote theme downloads. That remains forbidden by `.specs/aldvs-themes.md`.
- Supporting direct bare zip URLs without an index (`--theme https://.../x.zip`), version ranges (`^1.0`), or interactive authentication flows. Standard proxy environment variables (`HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY`) are honoured via `net/http`.
- Cryptographic signatures (PGP/Sigstore) in v1. The schema is versioned (`schemaVersion: 1`) so optional signature metadata can be added later without breaking existing indexes.

---

## 2. Detecting Remote vs. Local `--theme-dir`

`--theme-dir` accepts either a local filesystem path (default `.`) or an HTTP(S) URL:

| `--theme-dir` value | Mode | Index URL fetched | Base URL for relative entry `url` |
|---|---|---|---|
| `.`, `./themes`, `/opt/themes` | Local directory | n/a | n/a |
| `https://themes.example.org/aldvs` | Remote | `https://themes.example.org/aldvs/themes.json` | `https://themes.example.org/aldvs/` |
| `https://themes.example.org/aldvs/` | Remote | `https://themes.example.org/aldvs/themes.json` | `https://themes.example.org/aldvs/` |
| `https://themes.example.org/aldvs/themes.json` | Remote | `https://themes.example.org/aldvs/themes.json` | `https://themes.example.org/aldvs/` |
| `http://127.0.0.1:8080/themes` | Remote (loopback HTTP allowed) | `http://127.0.0.1:8080/themes/themes.json` | `http://127.0.0.1:8080/themes/` |
| `http://themes.example.org/aldvs` | **Error** unless `--allow-insecure-http` | Refused by default | — |
| `file://...`, `ftp://...`, `data:...` | **Error** (unsupported URI scheme) | Refused | — |

Rules:
- Any value with an explicit URI scheme (`^[a-zA-Z][a-zA-Z0-9+.-]*://`) is parsed as a URL. Only `https` (and `http` for loopback hosts `localhost`/`127.0.0.1`/`::1`, or for any host when `--allow-insecure-http` is explicitly set) is accepted; other schemes fail with a clear error instead of being treated as a local path.
- URLs with embedded userinfo (`user:pass@host`) or query/fragment components on `--theme-dir` are rejected.
- If the URL path ends with `/themes.json`, it is used as the index URL directly; otherwise `/themes.json` is appended without double slashes.

---

## 3. Index File Format (`themes.json`)

The remote repository exposes a UTF-8 JSON document named `themes.json`:

```json
{
  "schemaVersion": 1,
  "themes": [
    {
      "name": "corporate-base",
      "version": "1.0.0",
      "description": "Shared corporate fonts and colour palette.",
      "url": "corporate-base-1.0.0.zip",
      "sha256": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
    },
    {
      "name": "enterprise",
      "version": "1.2.0",
      "description": "Company reports.",
      "extends": "corporate-base@1.0.0",
      "url": "https://cdn.example.org/aldvs-themes/enterprise-1.2.0.zip",
      "sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  ]
}
```

### Field specification

| Field | Type | Required | Validation |
|---|---|---|---|
| `schemaVersion` | integer | yes | Must be `1`. Any other value is an error. |
| `themes` | array | yes | At most `4096` entries. May be empty (`[]`). |
| `themes[].name` | string | yes | Must match `^[a-z][a-z0-9-]*$` (`theme.ParseRef`). Must not equal a built-in theme name (`default`). |
| `themes[].version` | string | yes | Must be a valid SemVer 2.0.0 string (`theme.ParseVersion`). |
| `themes[].url` | string | yes | Non-empty relative path or absolute URL. Resolved against the directory of `themes.json` per RFC 3986. Must use `https` (or `http` only when `--theme-dir` is permitted `http`). No userinfo. |
| `themes[].sha256` | string | yes | Exactly 64 hexadecimal characters (`^[0-9a-fA-F]{64}$`, normalized to lowercase). Matches standard `sha256sum` output. |
| `themes[].description` | string | no | Human-readable summary (shown by `aldvs theme list` and `aldvs theme index list`). |
| `themes[].extends` | string | no | Informational hint (validated by `theme.ParseRef` if non-empty; checked for closure by `aldvs theme index check` and populated by `theme index build|add`). The authoritative `extends` during resolution is always read from `theme.yaml` inside the verified zip archive. |

### Index invariants

- Maximum index size: **4 MiB** (`maxIndexBytes = 4 << 20`). Larger responses are rejected while streaming.
- Duplicate `(name, version)` pairs within `themes.json` are an error naming the duplicate key (`enterprise@1.2.0`).
- Unknown optional fields are ignored within `schemaVersion: 1` for forward compatibility.
- Entries written by `aldvs theme index` are sorted deterministically by `name` ascending, then SemVer ascending, and formatted with 2-space indentation and trailing newline. The file is written with mode `0644`, so the web server that publishes it can read it.
- Unlike local `--theme-dir`, the remote zip URL filename does not have to match `NAME-VERSION.zip` (allowing content-addressed or CDN URLs such as `/blobs/<sha256>.zip`). Identity is enforced by comparing `theme.yaml` inside the verified archive against `entry.name` and `entry.version`.

---

## 4. Theme Selection and Resolution (`--theme` and `extends`)

### Selecting a theme

- With remote `--theme-dir`, `--theme` supports both forms (matching local `--theme-dir` rules in `.specs/aldvs-themes.md`):
  - `--theme NAME@VERSION`: looks up the exact `(name, version)` entry in `themes.json`. If missing, returns an error listing the versions available in `themes.json`.
  - `--theme NAME`: resolves to the highest SemVer **release** (non-prerelease) of `NAME` in `themes.json`; if only pre-releases exist, returns an error instructing the user to request an explicit `NAME@VERSION`.
- If `--theme` is omitted or `--theme default`, no network request is made; the built-in `default` theme is used.

### Resolving `extends` (Lazy, Single-Index Closure)

Resolution proceeds lazily so `aldvs` only downloads packs actually in the inheritance chain:

1. Fetch and validate `themes.json` (using cache/conditional GET per Section 5).
2. Look up the requested `Ref` in the parsed index.
   - If `Ref` is `default` (with no version or `@0.0.0`), resolve to the built-in `default` pack without network I/O.
3. Check cycle and chain depth **before** downloading:
   - If `key` (`name@version`) is already in the visited chain, fail immediately with `theme cycle: a@1.0.0 -> b@1.0.0 -> a@1.0.0`.
   - If chain length would exceed `maxChain` (`16`), fail immediately.
4. Obtain the zip bytes for the entry (from local cache if present and SHA-256 matches, otherwise HTTP GET from `entry.url`).
5. **Verify SHA-256 before opening the zip:** compute `sha256.Sum256(zipBytes)` and compare with `entry.sha256`. On mismatch, discard the bytes and fail with an error naming the theme, expected hash, and actual hash.
6. Parse and validate the zip in memory via `theme.OpenPackBytes(zipBytes, entry.URL)` (enforcing all `AUD-04` and `DEP-09` limits: max 256 MiB, max 4096 files, no symlinks, no path traversal, no YAML aliases, max YAML depth 32, max 1 MiB manifest).
7. **Verify manifest identity:** require `pack.Manifest.Name == entry.Name` and `pack.Manifest.Version.String() == entry.Version`. Any mismatch is a fatal error (`enterprise@1.2.0: manifest declares other@1.2.0`).
8. Inspect `pack.Manifest.Extends`:
   - If `Extends` is empty or `default`, terminate the chain with built-in `default`.
   - Otherwise, look up `pack.Manifest.Extends` **exclusively in the same `themes.json` index** (never on the local filesystem).
     - `NAME@VERSION` matches that exact entry; bare `NAME` selects the highest SemVer release of `NAME` in the same `themes.json`.
     - If not found in the same `themes.json`, fail with `theme "child@1.0.0" extends "parent@1.0.0": not found in <indexURL>`.
9. Repeat from step 3 until built-in `default` is reached, then merge the chain via `theme.MergeChain` and pass `[]render.ThemePack` to the renderer.

---

## 5. Caching, Reproducibility, and Offline Use

Remote themes are cached locally under `os.UserCacheDir()/aldvs/themes` (overridable via `ALDVS_THEME_CACHE`):

```text
<cache-dir>/
├── blobs/
│   └── <sha256>.zip                  # immutable, content-addressed zip packs (0600)
└── indexes/
    ├── <sha256(indexURL)>.json       # cached themes.json body (0600)
    └── <sha256(indexURL)>.meta.json  # {"url","etag","lastModified","fetchedAt"} (0600)
```

### Cache behaviour

- **Index (`themes.json`):**
  - By default, send a conditional `GET` using stored `ETag` (`If-None-Match`) and/or `Last-Modified` (`If-Modified-Since`).
  - On `304 Not Modified`, reuse the cached `themes.json` body.
  - On `200 OK`, validate the new `themes.json` before atomically updating the cache files (`os.CreateTemp` + `os.Rename`).
- **Pack blobs (`<sha256>.zip`):**
  - Before downloading `entry.url`, check `blobs/<entry.sha256>.zip`.
  - If present, read via `os.Root` (rejecting symlinks) and **re-verify its SHA-256** against `entry.sha256`.
  - If the hash matches, skip the download completely (zero pack network transfer).
  - If the cached file is corrupted (hash mismatch), log a warning, remove the corrupt file, and re-download from `entry.url`.
  - Newly downloaded blobs are written to the cache only **after** SHA-256 and `OpenPackBytes` succeed.
- **Unwritable cache directory** (e.g. read-only CI container): emit a warning to `stderr` and proceed entirely in memory without failing the build.
- **CLI cache controls:**
  - `--theme-refresh`: bypass cached index validators (fresh `GET` without `If-None-Match`) and re-download referenced blobs (still verifying SHA-256).
  - `--theme-offline`: make zero network requests; read `themes.json` and blobs solely from the local cache, failing clearly if either is absent.
  - `--theme-refresh` and `--theme-offline` together are a CLI error.

---

## 6. Safe Modes

Document attributes never control `--theme` or `--theme-dir`, so remote themes are solely operator-controlled. Safe modes bound external network access:

| Safe mode (`-S` / `--safe-mode`) | Remote `--theme-dir` |
|---|---|
| `unsafe` | Allowed |
| `safe` (default) | Allowed |
| `server` | Allowed |
| `secure` | **Refused** (no remote `--theme-dir`, even with `--theme-offline`) |

In `secure` mode, passing a remote `--theme-dir` returns an explicit error before any network or remote cache call is attempted.

---

## 7. Commands and CLI Output

### Shared theme-source options (`cli.ThemeDirOptions`)

Commands that resolve themes from a directory or remote index share:
- `--theme-dir` (default `.`): local directory of `NAME-VERSION.zip` packs, or HTTP(S) URL of a `themes.json` repository.
- `--theme-refresh`: bypass cached index and blobs, re-fetching from the remote server.
- `--theme-offline`: use only cached remote index and blobs; make no network requests.
- `--allow-insecure-http`: allow cleartext `http://` for non-loopback `--theme-dir` and entry URLs.

### Commands supporting remote `--theme-dir`

| Command | Behaviour |
|---|---|
| `aldvs document compile` | Resolves `--theme` (and its `extends` chain) from local or remote `--theme-dir`, enforces `-S secure` refusal, caches/verifies packs, and passes `[]render.ThemePack` to the renderer. |
| `aldvs theme show THEME` | Resolves `THEME` (`NAME` or `NAME@VERSION`) from local or remote `--theme-dir` and prints the effective YAML with source annotations. |
| `aldvs theme list` | Lists themes and versions available in `--theme-dir` (local directory or remote `themes.json`, plus built-in `default`), sorted by name and SemVer, formatted as tab-separated columns (`NAME@VERSION`, `SOURCE`, `EXTENDS`, `DESCRIPTION`). |
| `aldvs theme check` | Accepts local pack paths (`.zip` / directory), bare theme YAML files, or — when `--theme-dir` is given and an argument is a `NAME[@VERSION]` ref (not an existing file/dir) — fetches and deep-checks that theme and its inheritance chain (fonts, images, renderer validation). |

### Index management commands (`aldvs theme index <verb>`)

Following `aldvs <object> <verb>`:

| Command | Flags | Behaviour |
|---|---|---|
| `aldvs theme index init` | `-o`/`--output` (default `themes.json`), `-F`/`--force` | Writes a new empty `themes.json` (`{"schemaVersion": 1, "themes": []}`). Refuses to overwrite an existing file unless `--force`. |
| `aldvs theme index build DIR` | `-o`/`--output` (default `DIR/themes.json`), `--base-url` (optional URL prefix for entry `url`), `-F`/`--force` | Scans `DIR` for `NAME-VERSION.zip` packs, validates every pack (manifest, filename, no built-in name clash, no duplicate `name@version`), verifies single-index `extends` closure (all non-`default` parents exist in `DIR`), computes SHA-256 digests, and atomically writes a sorted `themes.json`. If `--base-url` is empty, `url` is the zip filename (`NAME-VERSION.zip`, relative to `themes.json`); otherwise `<base-url>/<filename>`. |
| `aldvs theme index add PACK.zip` | `-i`/`--index` (default `themes.json`), `--url` (explicit URL for this entry), `--base-url` (prefix joined with filename if `--url` omitted), `-F`/`--force` | Opens and validates `PACK.zip`, checks filename against manifest (`NAME-VERSION.zip`), computes SHA-256, populates `name`, `version`, `description`, `extends` (if non-`default`), `url`, and `sha256`, and inserts into `themes.json` (atomically, keeping sorted order). Fails if `(name, version)` already exists unless `--force` replaces it. Warns on `stderr` if `extends` points to a parent not yet present in the index. |
| `aldvs theme index remove NAME@VERSION` | `-i`/`--index` (default `themes.json`), `-F`/`--force` | Removes the exact `(name, version)` entry from `themes.json` atomically. Fails if not found. Refuses if another entry in the same index declares `extends` resolving to it (unless `--force`). |
| `aldvs theme index list` | `-i`/`--index` (default `themes.json`, accepts local file path or HTTP(S) URL), `--theme-refresh`, `--theme-offline`, `--allow-insecure-http` | Parses and lists every entry in the index (`NAME@VERSION`, `SHA256` prefix/full, `URL`, `EXTENDS`, `DESCRIPTION`). |
| `aldvs theme index check` | `-i`/`--index` (default `themes.json`, accepts local file path or HTTP(S) URL), `--verify-files` (hash and open local zip files for relative URLs), `--verify-remote` (fetch, verify SHA-256, and open remote packs), `--theme-refresh`, `--theme-offline`, `--allow-insecure-http` | Validates schema, required fields, name/SemVer/SHA-256 formats, uniqueness, single-index `extends` closure, cycles, and `maxChain <= 16`. With `--verify-files` or `--verify-remote`, also verifies SHA-256 and manifest `(name, version, extends)` match for every entry. Reports all problems before returning non-zero. |

### Terminal and log output (`.specs/aldvs-cli-experience.md`)

- All status and warnings go to `stderr`; `stdout` stays clean for `-o -` and machine-readable `list`/`show` output.
- Theme lines show source clearly:
  - `✓ loaded theme enterprise@1.2.0 (cached)`
  - `✓ fetched theme enterprise@1.2.0`
- Structured logs (`log/slog`) record redacted URLs (scheme, host, path only — never query strings or credentials), HTTP status, cache hit/miss, and elapsed time.

---

## 8. Threat Model

### Assets and Trust Boundaries

- **Trusted:** `aldvs` binary, built-in `default` theme, operator CLI arguments.
- **Untrusted:** remote HTTP(S) server responses (`themes.json`, HTTP headers, redirects, zip archives), local cache directory contents (may be corrupted or tampered with on shared hosts), AsciiDoc document content.
- **Boundary:** All network I/O stays in `internal/remotetheme` (CLI layer). `pkg/theme` performs pure parsing/validation on bytes; `pkg/render` receives only validated `[]render.ThemePack`.

### Threats and Mitigations

| ID | Threat | Attack Vector | Mitigation |
|---|---|---|---|
| **T-RT-01** | MITM / protocol downgrade | Attacker intercepts cleartext `http://` `themes.json` (or downgrades `https://` via 302 redirect) and replaces both `url` and `sha256` with a malicious pack. | Require `https://` by default (loopback `http://` allowed for local dev; non-loopback `http://` refused unless explicit `--allow-insecure-http`). Enforce `tls.VersionTLS12` minimum. Reject any `https -> http` redirect in `CheckRedirect`. Never disable TLS certificate verification. |
| **T-RT-02** | SSRF / cloud metadata probing | Compromised `themes.json` points an entry `url` (or an HTTP 302 redirect) to `http://169.254.169.254/...`, `https://127.0.0.1:...`, or `file:///etc/passwd`. | Restrict schemes strictly to `https` (and `http` only when permitted). Reject embedded userinfo. Cap redirects at `5`. Via `net.Dialer.Control`, always block link-local / cloud metadata (`169.254.0.0/16`, `fe80::/10`), multicast, and unspecified (`0.0.0.0`, `::`) addresses; block loopback (`127.0.0.0/8`, `::1`) whenever `--theme-dir` is non-loopback. Allow RFC1918 private intranet hosts (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`) so corporate internal theme servers work. Disable cookies (`Jar: nil`). Known limit: with `HTTPS_PROXY`/`HTTP_PROXY` set, the address check sees the proxy, not the target; the proxy then decides what is reachable. |
| **T-RT-03** | Tampered pack / zip bomb / path traversal / YAML bomb | Remote zip is modified in transit, spoofs uncompressed size, uses `../` or symlinks, contains YAML alias bombs, or has malformed fonts/images. | Enforce download byte cap (`256 MiB`) while streaming. Verify SHA-256 against `themes.json` **before** calling `zip.NewReader`. Parse exclusively through `theme.OpenPackBytes`, inheriting all `AUD-04` and `DEP-09` limits (`maxPackBytes = 256 MiB`, `maxPackFiles = 4096`, `maxManifestBytes = 1 MiB`, YAML depth `<= 32`, no YAML aliases, no symlinks, no traversal). |
| **T-RT-04** | Resource exhaustion / Slowloris / infinite stream | Server drips 1 byte/sec, hangs on headers, returns huge `themes.json`, or causes deep/cyclic download chains. | Set transport timeouts (`Dial`: 10s, `TLSHandshake`: 10s, `ResponseHeader`: 15s) and per-request context deadlines (`30s` for `themes.json`, `120s` for each pack zip). Wrap all bodies in `io.LimitReader(body, limit+1)` (`4 MiB` index, `256 MiB` zip). Cap entries per index (`4096`), redirects (`5`), and chain depth (`16`). |
| **T-RT-05** | Identity spoofing / cross-domain `extends` hijack | Entry `enterprise@1.2.0` points to a zip whose `theme.yaml` claims `other@1.0.0` or `default@0.0.0`, or extends a local theme on disk, or forms an `extends` cycle. | Verify `manifest.Name == entry.Name` and `manifest.Version == entry.Version`. Reject `default` in `themes.json`. Resolve all non-`default` parents strictly within the same `themes.json` (zero local fallback). Check cycle and depth **before** fetching each parent. |
| **T-RT-06** | Local cache poisoning / symlink attack / race condition | Malicious process pre-plants symlinks in cache dir, modifies cached zips, or two `aldvs` processes write the same blob concurrently. | Create cache dirs `0o700` and files `0o600`. Open cache reads via `os.Root` rejecting symlinks. Write via `os.CreateTemp` + `os.Rename` in the same directory (atomic POSIX replace). Re-verify SHA-256 on every cache read before opening the zip. |
| **T-RT-07** | Document-initiated SSRF (INV-3) | Untrusted `.adoc` file sets `:pdf-themesdir:` or `:pdf-theme:` to force an outbound fetch. | Preserved invariant: document attributes never select themes or theme directories; only CLI flags do. |

---

## 9. Architecture and Package Layout

| Package | Responsibility | Network? |
|---|---|---|
| `pkg/theme` | Add `OpenPackBytes(data []byte, path string) (*Pack, error)` (sharing one `openZipBytes` path with `openZip`). Add `Index`, `IndexEntry`, `ParseIndex(r io.Reader) (*Index, error)`, `(*Index).Write(w io.Writer) error`, `(*Index).Find(Ref)`, `(*Index).Add(entry, force)`, `(*Index).Remove(ref, force)`, `(*Index).CheckClosure()`, and `MergeChain([]*Pack) (*Resolved, error)`. | **No** (pure bytes/parsing) |
| `internal/remotetheme` *(new)* | URL normalization and scheme/host validation (`IsRemote`), hardened `http.Client` (TLS 1.2+, timeouts, redirect guard, `Dialer.Control` IP filter), content-addressed disk cache (`blobs/` and `indexes/`), `FetchIndex(ctx, rawURL, opts)`, and `Resolve(ctx, rawURL, ref, builtin, opts) (*theme.Resolved, error)` implementing lazy single-index closure. | **Yes** (CLI-only, injectable `*http.Client` + `ctx` + `*slog.Logger`) |
| `internal/cli` | Shared `ThemeDirOptions` flag struct and `LoadTheme(ctx, env, opts, ref)` helper used by `document compile`, `theme show`, `theme list`, and `theme check` to dispatch local `theme.ScanDir` vs. remote `remotetheme.Resolve`. | Calls `internal/remotetheme` |
| `internal/command/document` | Wire `cli.ThemeDirOptions` and `cli.LoadTheme` into `Compile.themePacks`, enforcing `-S secure` refusal for remote `--theme-dir`. | No direct HTTP |
| `internal/command/theme` | Wire `cli.ThemeDirOptions` into `Show`, `Check`, new `List`, and new `Index` (`init`, `build`, `add`, `remove`, `list`, `check`). | Calls `internal/cli` / `internal/remotetheme` |
| `pkg/render/...` | **Unchanged.** Continues receiving `[]render.ThemePack` bytes. | **No** |

---

## 10. Verification and Acceptance Criteria

All tests run hermetically against `net/http/httptest` (`NewTLSServer` and loopback `NewServer`), with zero reliance on external internet hosts:

1. **Index parsing, mutation, and closure (`pkg/theme`):**
   - Valid `themes.json` (absolute and relative URLs, multiple versions, optional `description`/`extends`).
   - Rejects missing/unsupported `schemaVersion`, invalid theme name, `name: "default"`, invalid SemVer, invalid/short/non-hex `sha256`, duplicate `(name, version)`, `> 4096` entries, `> 4 MiB` index, malformed JSON.
   - `Find(Ref)` supports both exact `NAME@VERSION` and bare `NAME` (highest SemVer release, refusing pre-release-only).
   - `Add`/`Remove`/`Write` preserve deterministic sorting, enforce duplicate/dependent-ref guards, and round-trip cleanly.
   - `CheckClosure` catches missing parents, cycles, and chains exceeding `maxChain = 16`.
   - `FuzzParseIndex` and `FuzzOpenPackBytes` pass with zero panics.
2. **Resolution & single-index closure (`internal/remotetheme`):**
   - Resolves single remote theme (`extends: default`) and multi-level chain (`child@1.0.0 -> parent@2.0.0 -> default`), both with explicit `NAME@VERSION` and bare `NAME`, lazily (unused entries in `themes.json` are never requested).
   - Fails if parent is absent from `themes.json`, even when a local zip of that parent exists in the working directory.
   - Detects cycles (`a@1.0.0 -> b@1.0.0 -> a@1.0.0`) before re-downloading `a@1.0.0`; enforces `maxChain = 16`.
   - Fails on SHA-256 mismatch before unzipping; fails on `theme.yaml` name or version mismatch against `themes.json`.
3. **Security controls:**
   - Refuses non-loopback `http://` by default and allows it with `--allow-insecure-http`; allows loopback `http://`; refuses `file://` / `ftp://` / userinfo / query URLs.
   - Refuses `https -> http` redirect downgrade and `> 5` redirects.
   - Refuses link-local / cloud metadata (`169.254.169.254`, `fe80::1`) and non-loopback-to-loopback targets; allows RFC1918 private intranet addresses.
   - Enforces `4 MiB` index cap, `256 MiB` zip cap, zip bomb / traversal / YAML alias checks, and context/header timeouts.
   - Refuses remote `--theme-dir` in `-S secure` mode (allowed in `unsafe`, `safe`, `server`).
4. **Caching & concurrency:**
   - Second compile sends `If-None-Match` (`304 Not Modified`) and skips blob download.
   - Corrupted cached blob fails SHA-256 verification and triggers clean re-download.
   - `--theme-refresh` forces fresh fetch; `--theme-offline` succeeds from cache and fails cleanly on miss; `--theme-refresh` + `--theme-offline` fails fast.
   - Read-only cache dir emits warning and still succeeds in memory.
   - Concurrent `Resolve` calls sharing one cache directory pass under `go test -race`.
5. **End-to-end CLI tests (`internal/command/document`, `internal/command/theme`):**
   - `aldvs document compile --theme-dir https://... --theme enterprise@1.2.0` (and bare `--theme enterprise`) renders PDF/HTML/DOCX with remote theme fonts, colours, and images (including inherited parent assets).
   - `aldvs theme list`, `aldvs theme show`, `aldvs theme check` work against local and remote `--theme-dir`.
   - `aldvs theme index init|build|add|remove|list|check` cover full lifecycle (including `--verify-files` and `--verify-remote`).
6. **Coverage & hygiene:**
   - `>= 80%` statement coverage on all new/modified code.
   - `go test -race ./...`, `golangci-lint`, `govulncheck`, and manual/documentation updates pass before commit.
