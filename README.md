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
  <img alt="Linux x86_64" src="https://img.shields.io/badge/Linux-x86__64-FCC624?logo=linux&amp;logoColor=black">
  <img alt="Windows x86_64" src="https://img.shields.io/badge/Windows-x86__64-0078D6?logo=windows&amp;logoColor=white">
</p>

<p align="center">
  <a href="#get-bula">Get Bula</a>
  · <a href="#three-ways-to-use-bula">Three ways to use it</a>
  · <a href="#how-sharing-works">How sharing works</a>
  · <a href="#how-bula-compares">How it compares</a>
  · <a href="#security">Security</a>
  · <a href="docs/usage.md">Usage</a>
  · <a href="CONTRIBUTING.md">Contributing</a>
</p>

Bula is a read-only file share. You start it on your machine, drop the files, and hand over a way in. The other person scans, types the PIN, and downloads. They can only read. You can add or remove files while they are connected. Chat is a private thread with each device.

![Bula Send tab, idle](docs/assets/send-idle.png)

## Get Bula

Bula supports **macOS**, **Linux**, and **Windows**. Precompiled builds are on **[GitHub Releases](https://github.com/agSant01/bula/releases)**. The links below always fetch the [latest release](https://github.com/agSant01/bula/releases/latest).

| Platform | Release artifact | What it is |
| --- | --- | --- |
| macOS 13+ Apple silicon | [`Bula.dmg`](https://github.com/agSant01/bula/releases/latest/download/Bula.dmg) | Desktop app |
| macOS 13+ Apple silicon | [`bula-darwin-arm64`](https://github.com/agSant01/bula/releases/latest/download/bula-darwin-arm64) | Same binary as inside the app; run from a terminal |
| Linux x86_64 | [`bula-linux-amd64`](https://github.com/agSant01/bula/releases/latest/download/bula-linux-amd64) | CLI and `bula ui` (WebKitGTK + GTK 4) |
| Windows x86_64 | [`bula-windows-amd64.exe`](https://github.com/agSant01/bula/releases/latest/download/bula-windows-amd64.exe) | CLI and `bula ui` (WebView2 at run time) |
| all | [`SHA256SUMS`](https://github.com/agSant01/bula/releases/latest/download/SHA256SUMS) | SHA-256 checksums for release files |

The macOS app and DMG are signed ad hoc, not with an Apple Developer ID. On a Mac that did not build them, macOS may block the first open until you allow it under System Settings > Privacy & Security > **Open Anyway**.

Sharing through the default **cloudflared** path needs the `cloudflared` binary on the host. It is not bundled with any build.

Need a platform library or a fresher build? See [CONTRIBUTING.md](CONTRIBUTING.md) and [docs/ci.md](docs/ci.md).

### Build from source

Needs Go 1.27.5 and `make`.

```sh
git clone https://github.com/agSant01/bula.git
cd bula
make build
./bin/bula ui
```

Platform libraries, `make app`, and a CLI-only build: [CONTRIBUTING.md](CONTRIBUTING.md).

## Three ways to use Bula

| | What it is | When to use it |
| --- | --- | --- |
| **Desktop app** | Native window (`Bula.app` on macOS, or `bula ui` on any supported OS). **Send**, **Receive**, and **Settings**. | Everyday sharing from your computer. Drop files, start a share, receive from another Bula. |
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

The six words come from the [EFF large word list](https://www.eff.org/dice) ([CC BY](https://www.eff.org/copyright)).

## How Bula compares

Several good tools move files between two machines. Bula's niche is the combination: the files stay on your machine, the recipient needs only a browser, it works across networks, and the tunnel that carries the share sees ciphertext, not files.

| Tool | How it works | Recipient needs | Where the files go |
| --- | --- | --- | --- |
| **Bula** | Serves a read-only share from your machine through cloudflared, ngrok, LAN P2P, or a Magic Wormhole relay; files are encrypted before they reach the tunnel | A browser, or Bula for the native path | Stay on your machine; the tunnel relays ciphertext |
| [OnionShare](https://onionshare.org) | Serves files from your machine as a Tor onion service protected by a private key | Tor Browser | Stay on your machine; reached over Tor |
| [FilePizza](https://github.com/kern/filepizza) | Browser-to-browser transfer over WebRTC, optional password; a CLI works with the website | A browser | Go directly between the two machines; the sender stays online |
| [Magic Wormhole](https://github.com/magic-wormhole/magic-wormhole) | A short single-use code and a PAKE; a transit relay helps when there is no direct path | Magic Wormhole installed | End-to-end encrypted between the two machines |
| [croc](https://github.com/schollz/croc) | A code phrase and PAKE, peer-to-peer with relay fallback; a browser version at getcroc.com works with the CLI | croc, or the getcroc.com page | End-to-end encrypted between the two machines |
| [LocalSend](https://github.com/localsend/localsend) | Nearby devices on the same local network, over HTTPS | LocalSend installed | Stay on the local network |

Choose OnionShare when anonymity matters more than convenience, Magic Wormhole or croc when both people can run the tool, and LocalSend when both devices share a network. Choose Bula when the other device can only open a browser and the files should not leave your machine.

## Security

Shares are download-only. The QR or link carries the words or the token. The PIN or passphrase travels separately, so the link alone does not open the share.

Bula builds with the FIPS 140-3 Go Cryptographic Module v1.26.0, CMVP [#5581](https://csrc.nist.gov/projects/cryptographic-module-validation-program/certificate/5581). That certificate covers the module, not the product as a whole.

Native Bula-to-Bula over TLS 1.3 TCP is CNSA-shaped: ML-KEM-1024, ML-DSA-87, and AES-256-GCM. The QUIC fallback starts with AES-128-GCM Initial packets, and the browser path uses hybrid post-quantum TLS so current browsers can connect; neither is CNSA 2.0.

File names, sizes, and contents are encrypted before they reach a tunnel, so cloudflared and ngrok relay ciphertext and see only addresses, timing, and how much data moves. They also deliver the web page to browser recipients, so a browser recipient trusts the provider to serve that page unchanged. Receiving with Bula instead of a browser removes that trust. Details: [What a tunnel provider can see](docs/security.md#what-a-tunnel-provider-can-see).

Join proofs, PIN lock, tunnels, and crypto detail: [docs/security.md](docs/security.md) and [docs/fips.md](docs/fips.md). Vulnerability reports: [SECURITY.md](SECURITY.md).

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

Patches are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) covers the build, checks, and security wording.

## License

[MIT](LICENSE)
