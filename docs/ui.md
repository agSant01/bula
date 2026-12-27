# UI

<img src="assets/icons/window.svg" width="20" alt=""> How to send and receive: [usage.md](usage.md).

This page covers the **Desktop app** (native window) and the **Web UI** (browser join page). The CLI is [cli.md](cli.md).

The native host window and the browser recipient page share one stylesheet, `web/shared/app.css`. The look is **monolith signet**: obsidian surfaces, titanium edges, and dark red for what acts. It comes from `web/themes/monolith-signet`.

The window is a Wails v3 webview: **WKWebView** on macOS, **WebKitGTK** on Linux, **WebView2** on Windows. `bula` without a webview (`-tags noui` or `CGO_ENABLED=0` on Unix) still runs share, receive, doctor, and tunnel. `bula ui` then says this build has no window.

- The product is called **Bula** on screens. The command is `bula`. The Go module is `github.com/gsantiago/bula`. Config lives under `~/.config/bula` on macOS and Linux, and `%APPDATA%\bula` on Windows.
- There is one dark theme. All colours are variables at the top of `app.css`. The QR code stays black on white so it scans.
- Dark red is for the main action and the selected choice. It is too dim for text on obsidian, so errors are light text with a red edge, and focus is a titanium outline.
- The hanging mark is one plate with a bail, a titanium ring, and a dark-red chevron. `mark.svg` is intact and `mark-open.svg` has an empty keyway. The plate never splits. Receive uses the plate-only crop: `mark-plate.svg` when sealed and `mark-plate-open.svg` when unlocked. The window header, favicon, and Mac app icon also use `mark-plate.svg`.
- Text is Source Sans 3, with Newsreader for the name and titles, in four sizes: 12, 14, 15, and 22 px in the window, and larger on phones and touch screens. Addresses, tokens, and codes are monospaced. Fonts are bundled. Nothing loads from a third party.
- Icons are line icons on a 24 px grid in `sprite.svg`.
- Nothing moves except a small spinner while something is loading and the download bars.

Sending and receiving run side by side in one window. The **Send** and **Receive** tabs are always there, and switching never stops a share or a download. A dark-red dot in a titanium ring marks a side that is live. Dropped files are used only on the Send tab.

Send: drop or choose files, or start with none. Pick who can reach the share, **cloudflared**, **P2P**, **Magic Wormhole (Bula to Bula)**, or **ngrok**, and the join mode, **Words and PIN** or **Token and passphrase**. Both modes have a QR; the difference is security. The window remembers both choices. trycloudflare vs named comes from the config file; those buttons stay hidden until it loads, so they do not jump. A small green dot next to cloudflared means it is logged in. If cloudflared or ngrok does not start, the share does not start. Wormhole hides Web UI join and the join-mode radios; the other computer must run Bula.

Settings (the sliders in the header) reads the config file before that screen opens, and writes `config.json` in the config directory as fields change, so there is no need to edit that file. Providers are a left-nav list. Cloudflare, P2P, Magic Wormhole, and ngrok each have a pane; Wormhole and ngrok are opt-in. cloudflared remains the default. It toggles **trycloudflare** and a **named tunnel**, and it prompts when cloudflared is not logged in. The CLI and `config.json` stay available. A named share will not start until login finishes or the hostname is set.

This computer has a lasting ID, two words and four digits such as `amber-falcon-4821`. The window shows it in the top bar on both tabs, and `bula doctor` prints it. Native Bula-to-Bula also shows the other machine's **Bula identity**: SHA-384 of its ML-DSA-87 public key (the pin) and the short id in the certificate. The sender sees each recipient that connected as Bula; native Receive sees the sender. That fingerprint identifies the install; joining still needs the PIN or passphrase. Settings → Identity shows this computer's fingerprint and can rotate it. Connected devices still get their own session ID when they sign in. The sender's list shows each device's ID, identity, address, and how long it has been connected, and the sender can disconnect one without stopping the share. Recipients see only their own ID and the sender. A new PIN signs every device off. They sign in again with the new PIN.

Chat is a bottom dock on the live share. It is **per recipient**: the sender sees a private thread for each connected device, and each recipient only sees their thread with the sender. Other people on the share cannot read it. The same threads work for Bula-to-Bula and for a browser on the share.

Live: the left side has the QR (both join modes), **Copy link**, and the PIN or passphrase. The right side has the address and words, or the token, and then the files. Files can be added, dropped, and removed while devices are connected.

Receive: one field takes an address, a link, or a token, and the form then asks only for what is missing. A token can also come from a file. New files can download as they are added. **See my connection** opens the TLS hop in sections: key exchange, then certificate. An **i** next to each field explains it. **PQC Secure** is post-quantum key agreement. **CNSA 2.0** is the full NSA suite. The Send tab has the same dropdown for this share and each connected device.

## Web UI

The browser recipient page asks the share which join mode it uses and shows the matching fields. A link or QR code already carries the words or the token, so a phone only asks for the PIN or the passphrase. A mistyped word is named before anything is sent. The list updates by itself, and `decrypt.js` rejects a file that was cut off. Recipients on this page do not install Bula.

Theme studies (separate from the live app) are in `web/themes/`. Open `web/themes/index.html` in a browser.
