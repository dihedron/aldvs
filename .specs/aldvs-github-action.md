# GitHub Action to compile documentation

- **Status:** Implemented in 0.16.0
- **Module:** `github.com/dihedron/aldvs`

## 1. Goal

Let any repository compile its AsciiDoc files with `aldvs` in a GitHub Actions workflow with one step, without building aldvs or installing Go:

```yaml
- uses: actions/checkout@v7
- uses: dihedron/aldvs@v0.21.1
  with:
    files: docs/**/*.adoc
    format: pdf
```

## 2. Design

A composite action, `action.yml` at the root of the repository, so `uses: dihedron/aldvs@<tag>` pins both the action and its signing key to one release.

1. **Install:** resolve the version (`latest` follows the redirect of `releases/latest`, no API token), download the archive of the runner's OS and architecture (Linux, macOS, Windows; amd64 and arm64) with `checksums.txt` and `checksums.txt.asc` from the GitHub release, verify the signature with `packaging/signing-key.asc` of the action's own checkout, verify the SHA-256 of the archive against `checksums.txt`, unpack, add to `PATH`.
2. **Compile:** run `aldvs document compile` over the files matched by `files`, writing into `output-dir`.
3. **Upload (optional):** when `artifact-name` is set, upload `output-dir` with `actions/upload-artifact` (pinned by commit).

### Inputs

| Input | Default | Meaning |
|---|---|---|
| `files` | *(required)* | Newline-separated paths or globs, relative to the workspace; `**` needs bash 4, so not on macOS runners (it is an error there) |
| `format` | `pdf` | Output format (`aldvs renderer list`) |
| `output-dir` | `aldvs-output` | Where the documents are written |
| `version` | `latest` | aldvs release, `latest`, `0.16.0` or `v0.16.0` |
| `options` | | Newline-separated renderer options `name=value` (`-O`) |
| `attributes` | | Newline-separated document attributes (`-a`) |
| `theme`, `theme-dir` | | The `--theme` and `--theme-dir` options |
| `strict` | `false` | `--strict`: refuse the extensions of aldvs in `.adoc` files |
| `artifact-name` | | Upload `output-dir` as a workflow artifact of this name |

Outputs: `output-dir`, `version` (the version installed).

## 3. Threat model

| ID | Threat | Mitigation |
|---|---|---|
| **T-GHA-01** | Tampered release or download (supply chain) | The checksums file must carry a valid detached signature by the packaging key shipped in the action's checkout (`VALIDSIG` by the key of that file, alone in a fresh keyring); the archive must match its line of `checksums.txt`; any failure stops the job. Downloads only from `github.com/dihedron/aldvs/releases` over HTTPS. |
| **T-GHA-02** | Script injection through inputs (`${{ inputs.x }}` expanded into shell) | Inputs reach the scripts only as environment variables, never interpolated into the script text; arguments are built as arrays, never through `eval` or unquoted expansion. |
| **T-GHA-03** | Option injection and path escape through `files` and `output-dir` | A path that starts with `-`, is absolute or has a `..` component is refused; every pattern must match at least one file. |
| **T-GHA-04** | Version input used to build a URL | `version` must match `x.y.z` (optional `v`) after resolving `latest`; nothing else reaches the URL. |
| **T-GHA-05** | Unsafe execution of untrusted documents | aldvs compiles in its default `safe` safe mode; the action exposes no switch to `unsafe`. Documents from forks are compiled with the permissions the calling workflow grants; the action needs none beyond `contents: read`. |
| **T-GHA-06** | Third-party action drift | `actions/upload-artifact` is pinned by commit SHA, as in the other workflows. |

## 4. Tests

- `.github/workflows/action.yml` runs the action from the checkout (`uses: ./`) on Linux, macOS and Windows against `.github/action-test/hello.adoc` and checks that the output exists.
- The install and compile scripts are run locally against a published release (checksum, signature, a tampered archive that must fail, a bad version, a path with `..`).
