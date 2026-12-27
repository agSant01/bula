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

`.github/workflows/release.yml` runs on tags named `v*` (for example `v0.1.0`). Three jobs each run `make ci`, then build one platform’s artifacts. A fourth **publish** job downloads them, writes combined checksums and release notes, and creates the GitHub Release on a tag push.

| Job | Runner | Output |
| --- | --- | --- |
| macOS artifacts | `macos-latest` | `Bula.dmg`, `bula-darwin-arm64` (`make darwin-dist`) |
| Linux binary | `ubuntu-latest` (Xvfb for `make ci`) | `bula-linux-amd64` |
| Windows binary | `windows-latest` | `bula-windows-amd64.exe` |
| Publish | `ubuntu-latest` | Merges artifacts, `SHA256SUMS`, `RELEASE_NOTES.md`, GitHub Release |

Release files:

| File | What |
| --- | --- |
| `dist/Bula.dmg` | macOS app plus Applications shortcut |
| `dist/bula-darwin-arm64` | macOS binary from the app bundle |
| `dist/bula-linux-amd64` | Linux x86_64 binary (GUI via WebKitGTK) |
| `dist/bula-windows-amd64.exe` | Windows x86_64 binary (GUI via WebView2) |
| `dist/SHA256SUMS` | SHA-256 of every file shipped on the release |
| `dist/RELEASE_NOTES.md` | Grouped changelog, artifact table, checksums |

The publish job uploads a single **`Bula-<version>-all`** Actions artifact. On a tag push, the same files attach to a [GitHub Release](https://github.com/agSant01/bula/releases) whose body is `RELEASE_NOTES.md`. Release notes omit Co-authored-by trailers.

A hand run (`workflow_dispatch`) uploads the bundle artifact and does not create a GitHub Release.

To publish a release:

```sh
git tag v0.1.1
git push origin v0.1.1
```

Use the next version tag. Push the tag to the GitHub remote.

## Platforms

| Platform | Status |
| --- | --- |
| macOS 13+ Apple silicon | CI, GUI build, `Bula.dmg` and `bula-darwin-arm64` on GitHub Releases |
| Linux x86_64 | CI under Xvfb, GUI build, `bula-linux-amd64` on GitHub Releases |
| Windows x86_64 | CI, GUI build (WebView2 at run time), `bula-windows-amd64.exe` on GitHub Releases |

Linux `.desktop` packaging and a Windows installer are not in CI yet; releases ship standalone binaries.
