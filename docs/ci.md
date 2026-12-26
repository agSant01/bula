# CI and release

CI and release both call the Makefile, so a hosted run and a local run use the same commands. FIPS-mode is `GOFIPS140=v1.26.0` (FIPS 140-3 Go Cryptographic Module in-process, CMVP #5581). Using that module is not a full FIPS 140-3 compliance claim for Bula. See [fips.md](fips.md).

There is no public git remote yet. The workflow files sit in `.github/workflows/` and will run on GitHub Actions after a GitHub remote exists. Do not invent a repository name.

Origin CI is Linux-only (`origin.ci.ts` jobs run in a Linux amd64 sandbox). It cannot build `Bula.app` or a DMG, so it is not used here.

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
make release       # DMG, bula-darwin-arm64, SHA256SUMS, RELEASE_NOTES.md
```

`make ci` is the loop to run before a push. `make release` is only needed when you want a macOS installer.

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

Release notes: `scripts/release-notes.sh` (also `make release-notes`) writes `dist/RELEASE_NOTES.md` from commits since the previous `v*` tag.

## Hosted (after a GitHub remote)

`.github/workflows/ci.yml` runs on branch pushes and pull requests (not on `v*` tags). Each OS installs Go from `go.mod`, then:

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

`.github/workflows/release.yml` runs on tags named `v*` (for example `v0.1.0`). It checks out full history (for the changelog), sets `VERSION` from the tag without the leading `v`, then:

```sh
make ci
make release VERSION="$VERSION"
```

That writes:

| File | What |
| --- | --- |
| `dist/Bula.dmg` | App plus Applications shortcut |
| `dist/bula-darwin-arm64` | Binary from the app bundle |
| `dist/SHA256SUMS` | SHA-256 of the DMG and the binary |
| `dist/RELEASE_NOTES.md` | Changelog: `git log` since the previous `v*` tag (all commits on the first tag) |

The workflow uploads those files as a GitHub Actions artifact and, on a tag push, attaches the DMG, binary, and checksums to a GitHub Release whose body is `RELEASE_NOTES.md`.

A hand run (`workflow_dispatch`) uploads the artifact and does not create a GitHub Release.

Once a GitHub remote exists, a release is:

```sh
git tag v0.1.0
git push origin v0.1.0
```

Do not invent a remote or a public repository name until one is chosen.

## Platforms

| Platform | Status |
| --- | --- |
| macOS (Apple silicon) | Checks, test, GUI build, ad hoc DMG |
| Linux | Checks and GUI compile in CI under Xvfb. No `.desktop` packaging yet |
| Windows | Checks and GUI compile in CI (WebView2 at run time). No installer yet |
