# CI and release

Bulla’s current product is a macOS app. CI and release both call the Makefile, so a hosted run and a local run use the same commands.

There is no public git remote yet. The workflow files sit in `.github/workflows/` and will run on GitHub Actions after a GitHub remote exists. Until then, run the same targets on this Mac.

Origin CI is Linux-only (`origin.ci.ts` jobs run in a Linux amd64 sandbox). It cannot build `Bula.app` or a DMG, so it is not used here.

Linux and Windows GUI packaging is future work. Do not add those jobs until those products exist. The Makefile already drops Darwin-only CGO version flags on other kernels so `make test` / `make build` can compile a CLI on Linux. Full GUI still needs WebKitGTK (Linux) or WebView2 (Windows) on that OS.

## Local

Needs Go 1.27.5 (see `go.mod`), a Mac with Apple silicon, and macOS 13 or later. CGO needs the Xcode command-line tools.

```sh
make test          # go test ./... with FIPS and the linker flags
make build         # bin/bula
make ci            # test then build (what the CI job runs)
make tidy-check    # go mod tidy, then fail if go.mod or go.sum changed
make app           # dist/Bula.app
make dmg           # dist/Bula.dmg
make release       # same as make dmg (what the release job runs on a tag)
```

`make ci` is the loop to run before a commit. `make dmg` is only needed when you want an installer.

Both the app and the DMG are signed ad hoc, not with an Apple Developer ID. They open on the Mac that built them. Another Mac needs System Settings > Privacy & Security > **Open Anyway**. Notarizing is separate and needs a paid Apple Developer account.

## Hosted (after a GitHub remote)

`.github/workflows/ci.yml` runs on branch pushes and pull requests (not on `v*` tags). On `macos-latest` it installs Go from `go.mod`, then:

```sh
make test
make build
make tidy-check
```

`.github/workflows/release.yml` runs on tags named `v*` (for example `v0.1.0`). It sets `VERSION` from the tag without the leading `v`, then:

```sh
make test
make release VERSION="$VERSION"
```

That writes `dist/Bula.dmg`, uploads it as a workflow artifact, and attaches it to a GitHub Release. You can also start that workflow by hand (`workflow_dispatch`) and pass a version; a hand run uploads the artifact and does not create a GitHub Release.

Once a GitHub remote exists, a release is:

```sh
git tag v0.1.0
git push origin v0.1.0
```

Do not invent a remote or a public repository name until one is chosen.

## Future platforms

| Platform | Status |
| --- | --- |
| macOS (Apple silicon) | Current product: test, build, DMG |
| Linux | CLI compile with `CGO_ENABLED=0` (or `-tags noui`). GUI needs WebKitGTK + CGO on a Linux machine. No packaging yet |
| Windows | CLI and GUI can cross-compile without CGO (WebView2 at run time). No installer yet |
