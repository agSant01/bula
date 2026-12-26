# CI and release

Bulla’s current product is a macOS app. CI and release both call the Makefile, so a hosted run and a local run use the same commands.

There is no public git remote yet. The workflow files sit in `.github/workflows/` and will run on GitHub Actions after a GitHub remote exists. Until then, run the same targets on this Mac.

Origin CI is Linux-only (`origin.ci.ts` jobs run in a Linux amd64 sandbox). It cannot build `Bula.app` or a DMG, so it is not used here.

Linux and Windows GUI packaging is future work. Do not add those jobs until those products exist. The Makefile already drops Darwin-only CGO version flags on other kernels so `make test` / `make build` can compile a CLI on Linux. Full GUI still needs WebKitGTK (Linux) or WebView2 (Windows) on that OS.

## Local

Needs Go 1.27.5 (see `go.mod`), a Mac with Apple silicon, and macOS 13 or later. CGO needs the Xcode command-line tools. `make ci` installs gofumpt, golangci-lint, and govulncheck into `bin/tools/` on first run.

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
make app           # dist/Bula.app
make dmg           # dist/Bula.dmg
make release       # DMG, bula-darwin-arm64, SHA256SUMS, RELEASE_NOTES.md
```

`make ci` is the loop to run before a push. `make release` is only needed when you want an installer.

Both the app and the DMG are signed ad hoc, not with an Apple Developer ID. They open on the Mac that built them. Another Mac needs System Settings > Privacy & Security > **Open Anyway**. Notarizing is separate and needs a paid Apple Developer account.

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

## Hosted (after a GitHub remote)

`.github/workflows/ci.yml` runs on branch pushes and pull requests (not on `v*` tags). On `macos-latest` it installs Go from `go.mod`, then:

```sh
make ci
```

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

## Future platforms

| Platform | Status |
| --- | --- |
| macOS (Apple silicon) | Current product: checks, test, build, DMG |
| Linux | CLI compile with `CGO_ENABLED=0` (or `-tags noui`). GUI needs WebKitGTK + CGO on a Linux machine. No packaging yet |
| Windows | CLI and GUI can cross-compile without CGO (WebView2 at run time). No installer yet |
