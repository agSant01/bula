# Usage

<p>
  <img src="../web/shared/mark-plate.svg" width="56" alt="Bula mark">
</p>

Bula is a read-only share. You start it, hand someone a code, and they download. Files stay on your computer except as downloads they asked for. You can add and remove files while people are connected.

There are three surfaces:

- **Desktop app** — the native window. Host a share, receive from another Bula, edit Settings.
- **CLI** — `bula share`, `bula receive`, and the rest of the command. Same share, from a terminal.
- **Web UI** — the join page a recipient opens in a browser. Phones use this. No Bula install on that device.

The person sharing uses the Desktop app or the CLI. Bula runs on **macOS**, **Linux**, and **Windows**. Get a build from [GitHub Releases](https://github.com/agSant01/bula/releases), or [build from source](../README.md#build-from-source).

![Idle Send tab](assets/send-idle.png)

## First run

### Desktop app

**macOS:** open **Bula.app** from the [v0.1.0 DMG](https://github.com/agSant01/bula/releases/download/v0.1.0/Bula.dmg), or run `bula ui`. Needs macOS 13 or later on Apple silicon. A downloaded copy is signed ad hoc. If macOS blocks it, allow it under System Settings > Privacy & Security > **Open Anyway**.

**Linux:** run `bula ui` from `bula-linux-amd64` (on releases after v0.1.0) or after `make build`. Needs WebKitGTK and GTK 4; see [ci.md](ci.md).

**Windows:** run `bula ui` from `bula-windows-amd64.exe` (on releases after v0.1.0) or after `make build`. Needs the WebView2 Runtime at run time.

On the **Send** tab: drop files (or start empty), leave **cloudflared** and **Words and PIN** unless you have a reason not to, then **Start sharing**. Hand them the QR. Send the PIN another way. They scan, type the PIN, and download.

That is enough for a phone on any network (Web UI), or another computer on Bula’s **Receive** tab.

### CLI

```sh
bula share                       # start now, add files later
bula receive --follow <address, link, token, or token file>
```

Needs the `bula` binary on your `PATH`, from a [GitHub Release](https://github.com/agSant01/bula/releases) (`bula-darwin-arm64`, `bula-linux-amd64`, or `bula-windows-amd64.exe`) or from `make build`. Sharing with the default provider also needs `cloudflared` installed.

### Web UI

The host must already be sharing. The recipient scans the QR or opens the link. The page asks for the PIN or the passphrase, then lists the files. Downloads decrypt on the device. Keep the page open until they finish.

Magic Wormhole has no Web UI path. Both sides run the Desktop app or the CLI.

## Desktop app

<img src="assets/icons/window.svg" width="18" alt=""> The window is 980×780. **Send** and **Receive** stay in the header. Switching tabs never stops a share or a download. A dark-red dot marks the side that is live. This computer’s ID (two words and four digits) sits in the top bar.

### Send

1. Drop files on the window, or **Choose files** / **Choose a folder**. You can start with none and add them after people connect.
2. **Who can reach it** picks the path out of this computer:

   | | Choice | What happens |
   | --- | --- | --- |
   | <img src="assets/icons/cloud.svg" width="18" alt=""> | **cloudflared** | Default. Phones on any network. trycloudflare gets a new address each time; a named tunnel keeps one hostname. |
   | <img src="assets/icons/wifi.svg" width="18" alt=""> | **P2P** | This Wi-Fi. Direct Bula-to-Bula. Browsers stay on the LAN and will warn about the certificate. |
   | <img src="assets/icons/splice.svg" width="18" alt=""> | **Magic Wormhole** | The other computer must run Bula. One peer. Recipients use the Desktop app or the CLI. |
   | <img src="assets/icons/ngrok.svg" width="18" alt=""> | **ngrok** | Phones on any network, through your ngrok account. |

   **Change Provider** opens Settings. The window remembers the last choice. If cloudflared or ngrok does not start, the share does not start. Pick **P2P** if you want this Wi-Fi.

3. **Join mode**. Both have a QR. The difference is security:

   | | Mode | What you hand over |
   | --- | --- | --- |
   | <img src="assets/icons/phone.svg" width="18" alt=""> | **Words and PIN** | Six words and a 6-digit PIN. Scan the QR, then type the PIN. |
   | <img src="assets/icons/token.svg" width="18" alt=""> | **Token and passphrase** | A long token and a passphrase. Scan the QR for the token; send the passphrase another way. |

   Wormhole hides Web UI join. Words and PIN only; the other Bula types both. There is nothing to scan. CLI: `--mode phone-join` or `--mode token-handoff`.

4. **Start sharing**.

Live, the left pane has the QR (both join modes), reach sentence, **Copy link**, PIN or passphrase. The right pane has the address and words (or the token), connected devices, and the file list. **Add files** / **Add a folder** updates every connected device. Chat is a bottom dock, one private thread per device.

![Live share with QR, PIN, and files](assets/send-live.png)

![Live token and passphrase](assets/send-token.png)

**Stop sharing** ends the origin and the tunnel. **New PIN** signs every device off; they join again with the new PIN.

Hotel and guest Wi-Fi often block phone-to-laptop LAN traffic. Leave **cloudflared** (or **ngrok**) selected there. **P2P** is for a network you trust, when both devices are on it.

### Receive

The **Receive** tab asks for an address, a link, or a token, then only for what is still missing: six words and a PIN, only the PIN for a link that already holds the words, or the passphrase for a token. Magic Wormhole: leave the address blank and enter the words and the PIN.

![Receive tab](assets/receive.png)

![Unlocked download sheet](assets/receive-open.png)

Pick a save folder. **Download new files as they are added** keeps pulling while the share is live. Chat on this tab is private with the sender. **See my connection** shows the TLS hop: key exchange and certificate separately, with **PQC Secure** and **CNSA 2.0**.

### Settings

The sliders in the header edit `~/.config/bula/config.json`. Providers are a left-nav list. Cloudflare, P2P, Magic Wormhole, and ngrok each have a pane, with **Use as default** and **Test reachability**. It toggles trycloudflare vs a named tunnel, and it prompts when cloudflared is not logged in. A named share will not start until login finishes or the hostname is set. **Join mode** in that list is the same Words and PIN / Token and passphrase choice as on Send. **Identity** shows this computer’s ML-DSA fingerprint and can rotate it. That identity is a fingerprint for native Bula-to-Bula, separate from signing in to a share. A live share keeps the old identity until you stop it; after one hour, old fingerprints stop matching.

![Settings, cloudflared](assets/settings.png)

![Settings, P2P](assets/settings-p2p.png)

![Settings, Magic Wormhole](assets/settings-wormhole.png)

![Settings, ngrok](assets/settings-ngrok.png)

## Web UI

The share origin serves a recipient page. A QR or link already carries the words or the token after `#`, so the phone only asks for the PIN or the passphrase. Downloads decrypt on the device. Keep the page open until they finish.

This is the path for phones and for anyone who should download without installing Bula. Another computer can use the same page, or the Desktop app / CLI.

## CLI

<img src="assets/icons/terminal.svg" width="18" alt=""> Same product, no window. Prefer prompts to `--words`, `--pin`, and `--passphrase`, which end up in shell history.

```sh
bula share                       # start now, add files later
bula share --local ./file        # this Wi-Fi only, no tunnel
bula share --provider wormhole
bula share --provider ngrok
bula share --mode token-handoff --token-file bula.token
bula receive --follow <address, link, token, or token file>
bula receive --words "six words in order" --pin 123456
bula doctor
bula tunnel status
```

While `bula share` runs, type or drop paths to add files. `ls` lists them, `rm <number>` removes one, `who` lists devices, `drop <id>` disconnects one, `pin` makes a new PIN. Chat: `chat` lists threads, `chat <id>` reads one, `say <id> <text>` sends. With one device, `say <text>` is enough.

`--follow` on receive stays connected and downloads files as they are added. It never replaces a file: a second `a.txt` becomes `a (2).txt`.

## What not to do

- Do not put the PIN or passphrase in the same message as the link. The link alone should not open the share.
- Do not pick **P2P** on hotel or guest Wi-Fi. Phones often cannot reach the laptop there.
- Do not pass `--pin`, `--words`, or `--passphrase` on a shared machine if you can type them at the prompt instead.
- Do not treat a LAN certificate warning as a bug. Accepting it means trusting that network.

Flags and live commands: [cli.md](cli.md). Join crypto: [security.md](security.md). Providers: [tunnel.md](tunnel.md). Window chrome: [ui.md](ui.md). FIPS-mode: [fips.md](fips.md).
