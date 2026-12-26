<p align="center">
  <img src="web/shared/mark-plate.svg" width="88" alt="Bula mark">
</p>

<h1 align="center">Bula</h1>

<p align="center">
  Read-only file share. Start a window, hand someone a QR code and a PIN,
  and they download on their phone or another computer. Files stay on yours.
</p>

<p align="center">
  <img alt="Go 1.27.5" src="https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&amp;logoColor=white">
  <img alt="FIPS 140-3" src="https://img.shields.io/badge/FIPS_140--3-v1.26.0-7A1A1A">
  <img alt="TLS 1.3 AES-256" src="https://img.shields.io/badge/TLS-1.3_AES--256-8e949e">
  <img alt="macOS 13+ Apple silicon" src="https://img.shields.io/badge/macOS-13%2B_Apple_silicon-111315?logo=apple&amp;logoColor=white">
</p>

<p align="center">
  <a href="docs/usage.md">Usage</a>
  · <a href="docs/cli.md">CLI</a>
  · <a href="docs/ui.md">UI</a>
  · <a href="docs/security.md">Security</a>
  · <a href="docs/architecture.md">Architecture</a>
</p>

Two Bula processes connect directly over FIPS QUIC/TLS by default. A browser path exists for devices that cannot run Bula, such as Android.

oneflare is a separate tool and is not replaced by this program.

The product on screens is **Bula**. The command is `bula`. The Go module is still `bulla`. Config lives under `~/.config/bula` on macOS and Linux, and `%APPDATA%\bula` on Windows.

## Usage

```sh
./bin/bula ui
```

That opens the native window (980×780). Sending and receiving run side by side.

1. **Send** — drop files or start empty. Pick who can reach the share and the join mode, then **Start sharing**.
2. Hand the other person the QR (or the address and six words) and, separately, the PIN. For Token and passphrase, send the token one way and the passphrase another. Both modes have a QR; the difference is security.
3. They scan, enter the PIN, and download. You can add or remove files while they are connected. Chat is a private thread with each device.

Full walkthrough, with the window and the CLI: [docs/usage.md](docs/usage.md).

[![Bula Send tab, idle](docs/assets/send-idle.png)](docs/assets/usage.mp4)

[Send and receive](docs/assets/usage.mp4) · [Join modes](docs/assets/usage-join.mp4) · [Settings and providers](docs/assets/usage-settings.mp4) · [send live](docs/assets/send-live.png) · [receive](docs/assets/receive.png)

### Who can reach it

| | Provider | Who it is for |
| --- | --- | --- |
| <img src="docs/assets/icons/cloud.svg" width="20" alt=""> | **cloudflared** (default) | Any network. Phones open HTTPS. trycloudflare or a named tunnel. |
| <img src="docs/assets/icons/wifi.svg" width="20" alt=""> | **P2P** | This Wi-Fi. Direct Bula-to-Bula; browsers stay on the LAN. |
| <img src="docs/assets/icons/splice.svg" width="20" alt=""> | **Magic Wormhole** | Two native Bula processes. No phone, no public address. |
| <img src="docs/assets/icons/ngrok.svg" width="20" alt=""> | **ngrok** | Any network, through your ngrok account. Phones open HTTPS. |

### Join mode

Both modes have a QR. The difference is security.

| | Mode | What you hand over |
| --- | --- | --- |
| <img src="docs/assets/icons/phone.svg" width="20" alt=""> | **Words and PIN** (default) | Six words plus a 6-digit PIN. The QR and link carry the words, not the PIN. |
| <img src="docs/assets/icons/token.svg" width="20" alt=""> | **Token and passphrase** | A long token plus a passphrase sent separately. The QR and link carry the token, not the passphrase. |

### CLI

<img src="docs/assets/icons/terminal.svg" width="18" alt=""> Same share, from a terminal. Prefer the window unless you are scripting.

```sh
bula share                       # start now, add files later
bula share --local ./file        # this Wi-Fi only, no tunnel
bula share --provider wormhole   # two native Bula processes; not a phone path
bula share --provider ngrok      # your ngrok account; phones can open https
bula share --mode token-handoff --token-file bula.token
bula receive --follow <address, link, token, or token file>
bula receive --words "six words in order" --pin 123456
bula doctor
bula tunnel status
```

Default config is `~/.config/bula/config.json` (Windows: `%APPDATA%\bula\config.json`). The window **Settings** view edits that file. `~/.bulla` is used only with `--home` or `BULLA_HOME`.

The word list in `internal/auth/words.txt` is the EFF large word list without its four hyphenated words, by the [Electronic Frontier Foundation](https://www.eff.org/dice), under [CC BY](https://www.eff.org/copyright).

## Docs

| | Topic |
| --- | --- |
| [Usage](docs/usage.md) | Window and CLI, start to download |
| [CLI](docs/cli.md) | Flags, live commands, chat |
| [UI](docs/ui.md) | Window layout, theme, icons |
| [Security](docs/security.md) | Join proofs, PIN lock, LAN trust |
| [Config](docs/config.md) | XDG and AppData paths, `config.json` |
| [Tunnels](docs/tunnel.md) | cloudflared, ngrok, Wormhole |
| [Architecture](docs/architecture.md) | Share, P2P, chat, origin |
| [FIPS](docs/fips.md) | Go Cryptographic Module, AES-256 |
| [CI](docs/ci.md) | `make ci`, macOS release |

## Build

Needs Go 1.27.5. The Mac GUI needs macOS 13 or later on Apple silicon and the Xcode command-line tools. Bulla refuses to start unless FIPS 140-3 mode is on (`GOFIPS140=v1.26.0`). The window uses WKWebView (macOS), WebKitGTK (Linux), or WebView2 (Windows).

```sh
make build
./bin/bula ui
```

CLI-only, no native window (no CGO, no WebKitGTK/WKWebView):

```sh
CGO_ENABLED=0 go build -tags noui -ldflags=-checklinkname=0 -o bin/bula ./cmd/bula
```

### Mac app

```sh
make app  # dist/Bula.app
make dmg  # dist/Bula.dmg, with a shortcut to Applications
```

Both are signed ad hoc, not with an Apple Developer ID. They open normally on the Mac that built them. On another Mac, macOS blocks a downloaded copy until the person allows it under System Settings > Privacy & Security > **Open Anyway**. Avoiding that needs a paid Apple Developer account, to sign and notarize the app.

The icon is `internal/ui/bula.icns`, drawn from `packaging/macos/icon.svg` (the plate mark in `web/shared/mark-plate.svg`). Sharing through a named tunnel also needs `cloudflared`, which is not in the app.

### CI

```sh
make ci       # fmt, tidy, vet, lint, vulncheck, test, build
make hooks    # install pre-commit / pre-push (see docs/ci.md)
make release  # DMG, binary, SHA256SUMS, release notes
```

`make ci` is what the macOS GitHub Actions job runs. `make release` is what the release job runs on a `v*` tag. There is no public remote yet; hosted CI starts after a GitHub remote exists. Linux and Windows GUI packaging is still future work; the Go CLI can already be compile-checked with `GOOS=linux` or `GOOS=windows` and `CGO_ENABLED=0`. See [docs/ci.md](docs/ci.md).
