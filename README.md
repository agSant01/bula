<p align="center">
  <img src="web/shared/mark-plate.svg" width="88" alt="Bula mark">
</p>

<h1 align="center">BVLΛ</h1>

<p align="center">
  Share files from your computer with a QR code and a PIN.
  Recipients download; the files stay on yours.
</p>

<p align="center">
  For anyone who wants to hand files to a phone or another computer
  without uploading them to a cloud drive.
</p>

<p align="center">
  <img alt="Go 1.27.5" src="https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&amp;logoColor=white">
  <img alt="FIPS 140-3 module v1.26.0, CMVP #5581" src="https://img.shields.io/badge/FIPS_140--3-v1.26.0_CMVP_%235581-1F4D3A">
  <img alt="TLS 1.3 AES-256" src="https://img.shields.io/badge/TLS-1.3_AES--256-8e949e">
  <img alt="macOS 13+ Apple silicon" src="https://img.shields.io/badge/macOS-13%2B_Apple_silicon-111315?logo=apple&amp;logoColor=white">
</p>

<p align="center">
  <a href="#get-bula">Get Bula</a>
  · <a href="#three-ways-to-use-bula">Three ways to use it</a>
  · <a href="#how-sharing-works">How sharing works</a>
  · <a href="#security">Security</a>
  · <a href="docs/usage.md">Usage</a>
  · <a href="CONTRIBUTING.md">Contributing</a>
</p>

Bula is a read-only file share. You start it on your machine, drop the files, and hand over a way in. The other person scans, types the PIN, and downloads. They can only read. You can add or remove files while they are connected. Chat is a private thread with each device.

![Bula Send tab, idle](docs/assets/send-idle.png)

## Get Bula

Precompiled macOS builds are on **[GitHub Releases](https://github.com/agSant01/bula/releases)**. The current release is [v0.1.0](https://github.com/agSant01/bula/releases/tag/v0.1.0).

| File | What it is |
| --- | --- |
| [`Bula.dmg`](https://github.com/agSant01/bula/releases/download/v0.1.0/Bula.dmg) | Desktop app for macOS 13 or later on Apple silicon |
| [`bula-darwin-arm64`](https://github.com/agSant01/bula/releases/download/v0.1.0/bula-darwin-arm64) | Same binary as inside the app; run it from a terminal |
| [`SHA256SUMS`](https://github.com/agSant01/bula/releases/download/v0.1.0/SHA256SUMS) | SHA-256 checksums for the DMG and the binary |

The app and the DMG are signed ad hoc, not with an Apple Developer ID. On a Mac that did not build them, macOS may block the first open until you allow it under System Settings > Privacy & Security > **Open Anyway**.

Sharing through the default **cloudflared** path needs the `cloudflared` binary on the host. It is not inside the app.

Linux and Windows GUI builds compile in CI. Packaged installers for those platforms are not published yet; build from source (below).

### Build from source

Needs Go 1.27.5. The Mac window needs macOS 13 or later on Apple silicon and the Xcode command-line tools. Linux needs WebKitGTK; Windows needs the WebView2 Runtime. See [docs/ci.md](docs/ci.md).

```sh
git clone https://github.com/agSant01/bula.git
cd bula
make build
./bin/bula ui
```

Mac app and DMG from a checkout:

```sh
make app  # dist/Bula.app
make dmg  # dist/Bula.dmg
```

CLI-only, no native window:

```sh
CGO_ENABLED=0 go build -tags noui -ldflags=-checklinkname=0 -o bin/bula ./cmd/bula
```

## Three ways to use Bula

| | What it is | When to use it |
| --- | --- | --- |
| **Desktop app** | Native window (`Bula.app`, or `bula ui`). **Send**, **Receive**, and **Settings**. | Everyday sharing from a Mac. Drop files, start a share, receive from another Bula. |
| **CLI** | The `bula` command: `share`, `receive`, `doctor`, `tunnel`. | Terminals, scripts, and machines without the window. Same share as the desktop app. |
| **Web UI** | The join page the host serves in a browser. Recipients open the QR or link; they do not install Bula. | Phones, and any device that should download without the native app. Magic Wormhole has no Web UI path. |

The person sharing uses the Desktop app or the CLI. Recipients on a phone use the Web UI. Recipients on another computer can use the Desktop app, the CLI, or the Web UI.

## Quick start

### Desktop app

1. Open **Bula.app** (or run `bula ui`).
2. On **Send**, drop files or start empty. Leave **cloudflared** and **Words and PIN** unless you have a reason to change them.
3. **Start sharing**. Hand over the QR. Send the PIN another way.

### CLI

```sh
bula share                       # start now, add files later
bula receive --follow <address, link, token, or token file>
```

While a share is live, type or drop paths to add files. Full flags: [docs/cli.md](docs/cli.md).

### Web UI

The recipient scans the QR or opens the link in a browser, enters the PIN (or the passphrase), and downloads. Keep the page open until the files finish. No Bula install on that device.

## How sharing works

1. **Send.** Drop files, or start empty and add them later. Pick who can reach the share and how they join, then start sharing.
2. **Hand it over.** Give them the QR (or the address and six words). Send the PIN another way. For Token and passphrase, send the token one way and the passphrase another.
3. **They download.** A phone uses the Web UI. Another computer can use Bula’s **Receive** tab, `bula receive`, or the same browser page.

![Live share with QR, PIN, and files](docs/assets/send-live.png)

![Receive tab](docs/assets/receive.png)

Walkthrough: [docs/usage.md](docs/usage.md).

### Who can reach it

| | Provider | Who it is for |
| --- | --- | --- |
| <img src="docs/assets/icons/cloud.svg" width="20" alt=""> | **cloudflared** (default) | Any network. Phones open HTTPS. trycloudflare or a named tunnel. |
| <img src="docs/assets/icons/wifi.svg" width="20" alt=""> | **P2P** | This Wi-Fi. Direct Bula-to-Bula; browsers stay on the LAN. |
| <img src="docs/assets/icons/splice.svg" width="20" alt=""> | **Magic Wormhole** | Two native Bula processes. Recipients need the Desktop app or the CLI. |
| <img src="docs/assets/icons/ngrok.svg" width="20" alt=""> | **ngrok** | Any network, through your ngrok account. Phones open HTTPS. |

Hotel and guest Wi-Fi often block phone-to-laptop LAN traffic. Leave **cloudflared** or **ngrok** selected there. **P2P** is for a network you trust, when both devices are on it.

Details: [docs/tunnel.md](docs/tunnel.md).

### How they join

Both modes have a QR. The difference is security.

| | Mode | What you hand over |
| --- | --- | --- |
| <img src="docs/assets/icons/phone.svg" width="20" alt=""> | **Words and PIN** (default) | Six words plus a 6-digit PIN. The QR and link carry the words, not the PIN. |
| <img src="docs/assets/icons/token.svg" width="20" alt=""> | **Token and passphrase** | A long token plus a passphrase sent separately. The QR and link carry the token, not the passphrase. |

The word list in `internal/auth/words.txt` is the EFF large word list without its four hyphenated words, by the [Electronic Frontier Foundation](https://www.eff.org/dice), under [CC BY](https://www.eff.org/copyright).

## Security

Shares are download-only. The QR or link carries the words or the token. The PIN or passphrase travels separately, so the link alone does not open the share.

Bula refuses to start unless FIPS-mode is on. It uses the FIPS 140-3 Go Cryptographic Module v1.26.0 in-process (`GOFIPS140=v1.26.0`), CMVP [#5581](https://csrc.nist.gov/projects/cryptographic-module-validation-program/certificate/5581). That certificate covers the module. Bula the product is outside that certificate; see [docs/fips.md](docs/fips.md). On Go 1.27.5, `GOFIPS140=certified` still selects module v1.0.0; that alias moves to v1.26.0 in Go 1.28.

Native Bula-to-Bula is TLS 1.3 over TCP (AES-256, ML-KEM-1024, ML-DSA-87). QUIC may fall back; its Initial packets are AES-128-GCM (RFC 9001), so that hop is outside CNSA 2.0. The Web UI path is hybrid PQC so phones can download; that path is also outside CNSA 2.0. Phone decrypt uses Web Crypto.

Join proofs, PIN lock, and LAN trust: [docs/security.md](docs/security.md). Vulnerability reports: [SECURITY.md](SECURITY.md).

## Docs

| | Topic |
| --- | --- |
| [Usage](docs/usage.md) | Desktop app, CLI, and Web UI |
| [CLI](docs/cli.md) | Flags, live commands, chat |
| [UI](docs/ui.md) | Window layout, theme, icons |
| [Security](docs/security.md) | Join proofs, PIN lock, LAN trust |
| [Config](docs/config.md) | XDG and AppData paths, `config.json` |
| [Tunnels](docs/tunnel.md) | cloudflared, ngrok, Wormhole |
| [Architecture](docs/architecture.md) | Share, P2P, chat, origin |
| [FIPS](docs/fips.md) | FIPS 140-3 module v1.26.0, CMVP #5581, AES-256 |
| [CI](docs/ci.md) | `make ci`, GitHub Actions, releases |
| [Contributing](CONTRIBUTING.md) | Checks, hooks, FIPS wording |
| [Security policy](SECURITY.md) | Vulnerability reports |

Config lives under `~/.config/bula` on macOS and Linux, and `%APPDATA%\bula` on Windows. The window **Settings** view edits that file.

## Contributing

```sh
make ci       # fmt, tidy, vet, lint, vulncheck, test, build
make hooks    # install pre-commit / pre-push (see docs/ci.md)
```

`make ci` is what the Linux, Windows, and macOS GitHub Actions jobs run. `make release` is what the macOS release job runs on a `v*` tag. See [CONTRIBUTING.md](CONTRIBUTING.md) and [docs/ci.md](docs/ci.md).

## License

[MIT](LICENSE)
