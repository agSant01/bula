<p align="center">
  <img src="web/shared/mark-plate.svg" width="88" alt="Bula mark">
</p>

<h1 align="center">Bula</h1>

<p align="center">
  Hand someone a QR code and a PIN. They download from your computer.
  The files stay on yours.
</p>

<p align="center">
  <img alt="Go 1.27.5" src="https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&amp;logoColor=white">
  <img alt="FIPS 140-3 module v1.26.0, CMVP #5581" src="https://img.shields.io/badge/FIPS_140--3-v1.26.0_CMVP_%235581-1F4D3A">
  <img alt="TLS 1.3 AES-256" src="https://img.shields.io/badge/TLS-1.3_AES--256-8e949e">
  <img alt="macOS 13+ Apple silicon" src="https://img.shields.io/badge/macOS-13%2B_Apple_silicon-111315?logo=apple&amp;logoColor=white">
</p>

<p align="center">
  <a href="#first-run">First run</a>
  · <a href="#how-a-share-works">How a share works</a>
  · <a href="#how-the-seal-holds">Security</a>
  · <a href="docs/usage.md">Usage</a>
  · <a href="docs/cli.md">CLI</a>
  · <a href="CONTRIBUTING.md">Contributing</a>
</p>

You start Bula on your machine, drop the files you want to share, and hand over a way in. The other person scans, types the PIN, and downloads. They can only read. You can add or remove files while they are connected. Chat is a private thread with each device.

Open the window, or run `bula`. Config lives under `~/.config/bula` on macOS and Linux, and `%APPDATA%\bula` on Windows.

![Bula Send tab, idle](docs/assets/send-idle.png)

## What you can do

- **Stay the host.** Files never upload to a cloud drive. Recipients download; they cannot write back.
- **One window.** Send and Receive sit side by side. A phone uses the browser page; another computer can use Bula.
- **Reach them where they are.** cloudflared (default) or ngrok for any network; P2P on this Wi-Fi; Magic Wormhole for two native Bula processes.
- **Two ways to join.** Words and PIN, or a token and a passphrase. Both have a QR. Send the PIN or passphrase on a second channel.
- **A live list.** Add or remove files while people are connected. Receive can keep pulling new ones.
- **Private chat.** One thread per device with you. Other people on the share cannot read it.

Bula is a read-only share, not a sync folder and not a place that stores files for you.

## First run

Needs Go 1.27.5. The Mac window needs macOS 13 or later on Apple silicon and the Xcode command-line tools.

```sh
make build
./bin/bula ui
```

Drop files (or start empty), pick who can reach the share, **Start sharing**, and hand over the QR and the PIN. Or open **Bula.app** after `make app`.

That is the usual path. The CLI does the same share from a terminal:

```sh
bula share                       # start now, add files later
bula receive --follow <address, link, token, or token file>
```

## How a share works

1. **Send.** Drop files, or start empty and add them later. Pick who can reach the share and how they join, then **Start sharing**.
2. **Hand it over.** Give them the QR (or the address and six words). Send the PIN another way. For Token and passphrase, send the token one way and the passphrase another.
3. **They download.** They scan, enter the PIN, and save the files. A phone can use the browser page. Another computer can use Bula’s **Receive** tab.

![Live share with QR, PIN, and files](docs/assets/send-live.png)

![Receive tab](docs/assets/receive.png)

Full walkthrough, window and CLI: [docs/usage.md](docs/usage.md).

### Who can reach it

| | Provider | Who it is for |
| --- | --- | --- |
| <img src="docs/assets/icons/cloud.svg" width="20" alt=""> | **cloudflared** (default) | Any network. Phones open HTTPS. trycloudflare or a named tunnel. |
| <img src="docs/assets/icons/wifi.svg" width="20" alt=""> | **P2P** | This Wi-Fi. Direct Bula-to-Bula; browsers stay on the LAN. |
| <img src="docs/assets/icons/splice.svg" width="20" alt=""> | **Magic Wormhole** | Two native Bula processes. No phone, no public address. |
| <img src="docs/assets/icons/ngrok.svg" width="20" alt=""> | **ngrok** | Any network, through your ngrok account. Phones open HTTPS. |

Hotel and guest Wi-Fi often block phone-to-laptop LAN traffic. Leave **cloudflared** or **ngrok** selected there. **P2P** is for a network you trust, when both devices are on it.

Bula writes its own named-tunnel ingress (`~/.config/bula/bula.yml`). oneflare is a separate tool; Bula leaves `~/.cloudflared/oneflare.yml` alone. See [docs/tunnel.md](docs/tunnel.md).

### How they join

Both modes have a QR. The difference is security.

| | Mode | What you hand over |
| --- | --- | --- |
| <img src="docs/assets/icons/phone.svg" width="20" alt=""> | **Words and PIN** (default) | Six words plus a 6-digit PIN. The QR and link carry the words, not the PIN. |
| <img src="docs/assets/icons/token.svg" width="20" alt=""> | **Token and passphrase** | A long token plus a passphrase sent separately. The QR and link carry the token, not the passphrase. |

The word list in `internal/auth/words.txt` is the EFF large word list without its four hyphenated words, by the [Electronic Frontier Foundation](https://www.eff.org/dice), under [CC BY](https://www.eff.org/copyright).

### From a terminal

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

Default config is `~/.config/bula/config.json` (Windows: `%APPDATA%\bula\config.json`). The window **Settings** view edits that file. `~/.bula` is used only with `--home` or `BULA_HOME`.

## How the seal holds

Shares are download-only. The QR or link carries the words or the token. The PIN or passphrase travels separately, so the link alone does not open the share.

Bula refuses to start unless FIPS-mode is on. It uses the FIPS 140-3 Go Cryptographic Module v1.26.0 in-process (`GOFIPS140=v1.26.0`), CMVP [#5581](https://csrc.nist.gov/projects/cryptographic-module-validation-program/certificate/5581). That validates the module. Bula itself is not a full FIPS 140-3 compliance claim. On Go 1.27.5, `GOFIPS140=certified` still selects module v1.0.0; that alias moves to v1.26.0 in Go 1.28.

Native Bula-to-Bula is TLS 1.3 over TCP (AES-256, ML-KEM-1024, ML-DSA-87). QUIC may fall back; its Initial packets are AES-128-GCM (RFC 9001), so that hop is not CNSA 2.0. A browser path exists for devices that cannot run Bula, such as Android; that path is hybrid PQC and not CNSA 2.0. Phone decrypt uses Web Crypto, not the Go module.

Details: [docs/fips.md](docs/fips.md). Join proofs, PIN lock, and LAN trust: [docs/security.md](docs/security.md).

## Docs

| | Topic |
| --- | --- |
| [Usage](docs/usage.md) | First run, window, and CLI |
| [CLI](docs/cli.md) | Flags, live commands, chat |
| [UI](docs/ui.md) | Window layout, theme, icons |
| [Security](docs/security.md) | Join proofs, PIN lock, LAN trust |
| [Config](docs/config.md) | XDG and AppData paths, `config.json` |
| [Tunnels](docs/tunnel.md) | cloudflared, ngrok, Wormhole |
| [Architecture](docs/architecture.md) | Share, P2P, chat, origin |
| [FIPS](docs/fips.md) | FIPS 140-3 module v1.26.0, CMVP #5581, AES-256 |
| [CI](docs/ci.md) | `make ci` on Linux, Windows, and macOS |
| [Contributing](CONTRIBUTING.md) | Checks, hooks, FIPS wording |
| [Security policy](SECURITY.md) | Vulnerability reports |

## Build

The Go module is `github.com/gsantiago/bula`. The window uses WKWebView (macOS), WebKitGTK (Linux), or WebView2 (Windows).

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

### Checks

```sh
make ci       # fmt, tidy, vet, lint, vulncheck, test, build
make hooks    # install pre-commit / pre-push (see docs/ci.md)
make release  # DMG, binary, SHA256SUMS, release notes
```

`make ci` is what the Linux, Windows, and macOS GitHub Actions jobs run. Linux GUI compile uses WebKitGTK under Xvfb. `make release` is what the macOS release job runs on a `v*` tag (ad hoc DMG). There is no public remote yet; hosted CI starts after a GitHub remote exists. See [docs/ci.md](docs/ci.md). License: [MIT](LICENSE).
