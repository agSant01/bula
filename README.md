# bulla

Read-only file share. Two Bulla instances connect directly over FIPS QUIC/TLS by default. A browser path exists for devices that cannot run Bulla, such as Android.

oneflare is a separate tool and is not replaced by this program.

## Build

```sh
make build
./bin/bula ui
```

This compiles with `GOFIPS140=v1.26.0`. Bulla refuses to start unless FIPS 140-3 mode is on.

### Mac app

```sh
make app  # dist/Bula.app
make dmg  # dist/Bula.dmg, with a shortcut to Applications
```

Both are signed ad hoc, not with an Apple Developer ID. They open normally on the Mac that built them. On another Mac, macOS blocks a downloaded copy until the person allows it under System Settings > Privacy & Security > **Open Anyway**. Avoiding that needs a paid Apple Developer account, to sign and notarize the app.

The app needs macOS 13 or later on Apple silicon. Sharing through a named tunnel also needs `cloudflared`, which is not in the app.

The icon is `internal/ui/bula.icns`, drawn from `packaging/macos/icon.svg` (the plate mark in `web/shared/mark-plate.svg`).

### CI

```sh
make ci       # fmt, tidy, vet, lint, vulncheck, test, build
make hooks    # install pre-commit / pre-push (see docs/ci.md)
make release  # DMG, binary, SHA256SUMS, release notes
```

`make ci` is what the macOS GitHub Actions job runs. `make release` is what the release job runs on a `v*` tag. There is no public remote yet; hosted CI starts after a GitHub remote exists. Linux and Windows builds are future work. See `docs/ci.md`.

## Usage

```sh
bula share                       # start now, add files later
bula share --local ./file-or-dir # this Wi-Fi only, no tunnel
bula share --provider wormhole   # two native Bula processes; not a phone path
bula share --provider ngrok      # your ngrok account; phones can open https
bula share --mode token-handoff --token-file bula.token
bula receive --follow <address, link, token, or token file>
bula receive --words "six words in order" --pin 123456
bula ui
bula doctor
bula tunnel status
```

Pick how people join when you start a share:

- **Phone join**, the default, for when the phone only has the link or the QR code. The share shows an address, six words, and a six-digit PIN. A phone scans the code and enters the PIN on Cloudflare, ngrok, or this Wi-Fi. Magic Wormhole is Bula-to-Bula only: the other computer runs Bula and types the words and PIN; there is no public address to scan. Another computer can also open a Cloudflare, ngrok, or LAN address in a browser or with Bula, and enter the words and the PIN.
- **Token handoff**, for when you have a second way to reach the person. The share shows a long token and a passphrase. Send the token as text, as a link, or as a file on a USB stick, and send the passphrase separately. It is never in the token, the link, or the QR code.

Files added later appear on connected devices by themselves.

Default config lives under XDG directories (`~/.config/bula/config.json`). The window Settings view edits that file. `~/.bulla` is used only with `--home` or `BULLA_HOME`.

The word list in `internal/auth/words.txt` is the EFF large word list without its four hyphenated words, by the [Electronic Frontier Foundation](https://www.eff.org/dice), under [CC BY](https://www.eff.org/copyright).

See `docs/` for architecture, security, FIPS, config, tunnels, UI, and CI.
