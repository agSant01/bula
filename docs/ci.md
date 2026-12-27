# CI and release

CI and release both call the Makefile, so a hosted run and a local run use the same commands. FIPS-mode is `GOFIPS140=v1.26.0` (FIPS 140-3 Go Cryptographic Module in-process, CMVP #5581). That certificate covers the module. See [fips.md](fips.md).

The public repository is [github.com/agSant01/bula](https://github.com/agSant01/bula). GitHub Actions runs the workflows in `.github/workflows/`.

## Local

Needs Go 1.27.5 (see `go.mod`) and `make`. `make ci` installs gofumpt, golangci-lint, and govulncheck into `bin/tools/` on first run.

| Platform | Extra tools | GUI in `make build` |
| --- | --- | --- |
| macOS 13+ Apple silicon | Xcode command-line tools | WKWebView (CGO) |
| Linux | `pkg-config`, GCC, `libgtk-4-dev`, `libwebkitgtk-6.0-dev` | WebKitGTK (CGO). Headless: wrap with `xvfb-run` |
| Windows | Git Bash, GNU make, WebView2 Runtime at run time | WebView2 (no CGO) |

CLI-only on Unix: `CGO_ENABLED=0` or `-tags noui` (no window; `bula ui` exits with ErrNoUI).

```sh
make fmt           # gofumpt -w
make fmt-check     # fail if gofumpt would change a file
make tidy-check    # go mod tidy, then fail if go.mod or go.sum changed
make vet           # go vet ./...
make lint          # golangci-lint (standard set)
make vulncheck     # govulncheck ./...
make test          # go test ./... with FIPS and the linker flags
make build         # bin/bula
make ci            # fmt-check tidy-check vet lint vulncheck test build
make app           # dist/Bula.app (macOS)
make dmg           # dist/Bula.dmg (macOS)
make darwin-dist   # dist/Bula.dmg + dist/bula-darwin-arm64 (macOS)
make linux-dist    # dist/bula-linux-amd64
make windows-dist  # dist/bula-windows-amd64.exe
make checksums     # dist/SHA256SUMS for whatever release files are in dist/
make release-notes # dist/RELEASE_NOTES.md (grouped changelog)
make sbom          # dist/bula.cdx.json (CycloneDX SBOM of the bula binary)
make reproducible-check # build the Windows binary twice in different folders; fail if they differ
make release       # darwin-dist + checksums + release-notes (local macOS packaging)
```

`make ci` is the loop to run before a push. On macOS, `make release` builds a local DMG plus release notes. Tagged GitHub Releases build all platforms in CI.

Both the app and the DMG are signed ad hoc, not with an Apple Developer ID. They open on the Mac that built them. Another Mac needs System Settings > Privacy & Security > **Open Anyway**. Notarizing is separate and needs a paid Apple Developer account.

The DMG uses `diskutil image create` when that subcommand exists, otherwise `hdiutil create`.

## Git hooks

```sh
make hooks
```

That sets `core.hooksPath` to `scripts/githooks/` (repo-local, not `~/.git/hooks`). After that:

| Hook | Runs | Why |
| --- | --- | --- |
| pre-commit | `make fmt-check tidy-check vet` | Fast, no network |
| pre-push | `make lint vulncheck` | Lint cache after the first run; vulncheck needs the Go vulnerability database |

Tests stay in `make ci` and GitHub Actions so commits stay quick. Skip a hook with `git commit --no-verify` or `git push --no-verify`.

Release notes: `scripts/release-notes.sh` (also `make release-notes`) writes `dist/RELEASE_NOTES.md` with grouped changes since the previous `v*` tag, an artifact table, and checksums when `dist/SHA256SUMS` exists.

## Hosted CI

`.github/workflows/ci.yml` runs on branch pushes and pull requests (not on `v*` tags). It skips when every changed path is Markdown, under `docs/`, `LICENSE`, or HTML under `web/shared/`. Go, `web/**/*.js`, the Makefile, and workflow files still run `make ci`. GitHub matches pull-request filters against the whole PR diff, so a later docs-only commit on a PR that already changes Go still runs CI. The release workflow is unchanged. Each OS installs Go from `go.mod`, then:

```sh
make ci
./bin/bula doctor
```

| Job | Runner | GUI compile | Display |
| --- | --- | --- | --- |
| macOS checks | `macos-latest` | WKWebView / CGO | Native |
| Linux checks | `ubuntu-latest` | WebKitGTK + GTK 4 / CGO | Xvfb (`xvfb-run --auto-servernum`) |
| Windows checks | `windows-latest` | WebView2, no CGO | Git Bash + GNU make |

Unix-only tests (`//go:build unix`) do not run on Windows. Packaging for Linux (`.desktop`) and Windows (installer) is not in these jobs.

## Releases

`.github/workflows/release.yml` runs on tags named `v*` (for example `v0.1.0`). Three jobs each run `make ci`, then build one platform’s artifacts, with no Go build cache. An **assemble** job downloads them and writes combined checksums and release notes. On a tag push, a last **publish** job checks every file against `SHA256SUMS`, signs a build provenance attestation for each file, and creates the GitHub Release. Only that job can write to the repository, and it runs no repository code.

| Job | Runner | Output |
| --- | --- | --- |
| macOS artifacts | `macos-latest` | `Bula.dmg`, `bula-darwin-arm64` (`make darwin-dist`) |
| Linux binary | `ubuntu-latest` (Xvfb for `make ci`) | `bula-linux-amd64` |
| Windows binary | `windows-latest` | `bula-windows-amd64.exe` |
| Assemble | `ubuntu-latest` | Merges artifacts, `SHA256SUMS`, `RELEASE_NOTES.md` |
| Publish | `ubuntu-latest` | Checks `SHA256SUMS`, signs provenance, creates the GitHub Release |

Release files:

| File | What |
| --- | --- |
| `dist/Bula.dmg` | macOS app plus Applications shortcut |
| `dist/bula-darwin-arm64` | macOS binary from the app bundle |
| `dist/bula-linux-amd64` | Linux x86_64 binary (GUI via WebKitGTK) |
| `dist/bula-windows-amd64.exe` | Windows x86_64 binary (GUI via WebView2) |
| `dist/SHA256SUMS` | SHA-256 of every file shipped on the release |
| `dist/RELEASE_NOTES.md` | Grouped changelog, artifact table, checksums |
| `dist/bula.cdx.json` | CycloneDX SBOM: every module the binary links, with licenses |
| `bula-<version>.intoto.jsonl` | Signed build provenance for every file above (attached to the GitHub Release) |

The assemble job uploads a single **`Bula-<version>-all`** Actions artifact. On a tag push, the same files attach to a [GitHub Release](https://github.com/agSant01/bula/releases) whose body is `RELEASE_NOTES.md`. Release notes omit Co-authored-by trailers.

A hand run (`workflow_dispatch`) uploads the bundle artifact and does not create a GitHub Release.

To publish a release:

```sh
git tag v0.1.1
git push origin v0.1.1
```

Use the next version tag. Push the tag to the GitHub remote.

## Verify a download

Each release file has a signed build provenance attestation: a record, signed by GitHub for this repository's release workflow, of the commit and workflow that built it. To check a file with the GitHub CLI:

```sh
gh attestation verify bula-linux-amd64 --repo agSant01/bula
```

To check it offline, with the bundle attached to the same release:

```sh
gh attestation verify bula-linux-amd64 --repo agSant01/bula --bundle bula-0.1.2.intoto.jsonl
```

To check a download against the checksums:

```sh
shasum -a 256 -c SHA256SUMS --ignore-missing
```

To read the signed SBOM attached to a binary:

```sh
gh attestation verify bula-linux-amd64 --repo agSant01/bula --predicate-type https://cyclonedx.org/bom
```

## Reproducible builds

Every build passes `-trimpath`, so a binary carries module paths, not the folders of the machine that built it, and the same commit and toolchain give the same bytes. The CI job **Reproducible build** runs `make reproducible-check`, which builds the Windows binary from two checkouts in different folders and fails unless they match. The Windows binary is pure Go, so it builds on any runner; the Linux and macOS binaries use CGO and also depend on the C toolchain and system libraries of the machine that builds them.

The SBOM omits its serial number and timestamp, so the same commit gives the same `bula.cdx.json`.

## Workflow security

Every action is pinned to a full commit SHA, with its version in a comment, and Dependabot (`.github/dependabot.yml`) proposes updates weekly after a seven-day cooldown. Checkouts do not keep the token on disk (`persist-credentials: false`). `.github/workflows/security.yml` runs [zizmor](https://docs.zizmor.sh) on workflow changes and weekly, and runs `make vulncheck` weekly so a new advisory is caught even when the code has not changed. `.github/workflows/scorecard.yml` runs the [OpenSSF Scorecard](https://scorecard.dev) weekly.

## Platforms

| Platform | Status |
| --- | --- |
| macOS 13+ Apple silicon | CI, GUI build, `Bula.dmg` and `bula-darwin-arm64` on GitHub Releases |
| Linux x86_64 | CI under Xvfb, GUI build, `bula-linux-amd64` on GitHub Releases |
| Windows x86_64 | CI, GUI build (WebView2 at run time), `bula-windows-amd64.exe` on GitHub Releases |

Linux `.desktop` packaging and a Windows installer are not in CI yet; releases ship standalone binaries.
