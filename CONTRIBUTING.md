# Contributing

The product on screens is **Bula**. The command is `bula`. The Go module path is `github.com/gsantiago/bula`. Source lives at [github.com/agSant01/bula](https://github.com/agSant01/bula).

Users get builds from [GitHub Releases](https://github.com/agSant01/bula/releases). Everyday use is the Desktop app, the CLI, or the Web UI: [docs/usage.md](docs/usage.md).

## Build from source

```sh
git clone https://github.com/agSant01/bula.git
cd bula
make build
./bin/bula ui
```

macOS app and DMG from a checkout: `make app` and `make dmg` (see [docs/ci.md](docs/ci.md)).

CLI without a native window on Unix:

```sh
CGO_ENABLED=0 go build -tags noui -ldflags=-checklinkname=0 -o bin/bula ./cmd/bula
```

## Build and checks

Needs Go 1.27.5 (see `go.mod`) and `make`. FIPS-mode is required: `GOFIPS140=v1.26.0`. That is the in-process FIPS 140-3 Go Cryptographic Module, CMVP #5581. Do not use `GOFIPS140=certified` on this toolchain; that alias still selects module v1.0.0, which has no ML-DSA. Starting with Go 1.28, `certified` selects v1.26.0.

```sh
make ci       # fmt-check tidy-check vet lint vulncheck test build
make hooks    # repo-local core.hooksPath=scripts/githooks
make test
make build
```

`make ci` is what GitHub Actions runs on Linux, Windows, and macOS. Details: [docs/ci.md](docs/ci.md).

| Platform | GUI in `make ci` | Notes |
| --- | --- | --- |
| macOS | WKWebView (CGO) | Xcode command-line tools. Releases ship `Bula.dmg` and `bula-darwin-arm64`. |
| Linux | WebKitGTK + GTK 4 (CGO) | `libgtk-4-dev` and `libwebkitgtk-6.0-dev`. CI wraps the job in Xvfb. Releases ship `bula-linux-amd64`. `CGO_ENABLED=0` or `-tags noui` is CLI-only. |
| Windows | WebView2 | No CGO. WebView2 Runtime at run time. Releases ship `bula-windows-amd64.exe`. `make` recipes run under bash (Git Bash). |

## Git hooks

```sh
make hooks
```

Sets `core.hooksPath` to `scripts/githooks/` (this repo only).

| Hook | Runs |
| --- | --- |
| pre-commit | `make fmt-check tidy-check vet` |
| pre-push | `make lint vulncheck` |

Tests stay in `make ci`. Skip a hook with `--no-verify`.

## Docs and claims

- Product security: [docs/security.md](docs/security.md)
- Vulnerability reports: [SECURITY.md](SECURITY.md)
- FIPS-mode / CNSA-shaped wording: [docs/fips.md](docs/fips.md)

The Go module is FIPS 140-3 validated (CMVP #5581). Describe Bula the product as using that module, and keep product-level FIPS 140-3 and CNSA 2.0 claims off. Native TLS 1.3 over TCP is CNSA-shaped (AES-256, ML-KEM-1024, ML-DSA-87). QUIC Initial is AES-128-GCM (RFC 9001). The browser path is hybrid PQC. Phone decrypt uses Web Crypto, not the Go module.

## Secrets

Do not commit credentials, tokens, private keys, `.env` files, or machine config under `~/.config/bula` / `%APPDATA%\bula`. `.gitignore` already drops `.env`, `*.pem`, and `*.key`.
