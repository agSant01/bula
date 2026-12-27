# CLI

<img src="assets/icons/terminal.svg" width="20" alt=""> The CLI is one of three ways to use Bula. Desktop app and Web UI: [usage.md](usage.md).

```
bula share [--mode phone-join|token-handoff] [--provider cloudflare|p2p|wormhole|ngrok] [--token-file path] [--local] [--snapshot] [files...]
bula receive [--out dir] [--follow] [--words text] [--pin digits] [--passphrase text] [address, link, token, or token file]
bula ui
bula doctor [--rotate-identity]
bula tunnel status
bula completion bash|zsh|fish|powershell
```

Persistent flag: `--home`.

`bula ui` opens the Desktop app. `bula share` hosts a share from the terminal. Recipients on a phone open the Web UI from the QR or link.

`bula share` can start with no files. It prints this computer's ID and ML-DSA fingerprint. While it runs, type or drop paths into the terminal to share more. `ls` lists the files, `rm <number>` removes one, `who` lists connected devices (ID, Bula identity, address, how long), `drop <id>` disconnects one device, `connection` prints this share's TLS profile and each device's hop, and `pin` makes a new PIN in a Words and PIN share. Chat is private per device: `chat` lists threads, `chat <id>` reads one, and `say <id> <text>` sends to that device. With only one device connected, `say <text>` is enough.

`bula receive --follow` can chat with the sender on that same private thread. Other recipients never see it. Native receive prints the sender's Bula identity (short cert id and SHA-384 fingerprint). That fingerprint identifies the other install; it is separate from the PIN or passphrase.

`bula doctor` prints the instance ID, the ML-DSA fingerprint, and the TLS policy, including that PQC Secure is key agreement and CNSA 2.0 is the full suite. `--rotate-identity` generates a new key and cert. A live share keeps the old identity until it stops. After one hour, old fingerprints stop matching.

`--mode` picks the join mode: `phone-join` (Words and PIN, the default) or `token-handoff` (Token and passphrase). Both use a QR. The difference is security: six words plus a PIN, or a long token plus a passphrase. `--token-file` also writes the token, without the passphrase, to a new file that only you can read. It never replaces a file.

`--provider` picks how people reach the share: `cloudflare` (default), `p2p` (this Wi-Fi), `wormhole` (two native Bula processes through a transit splice), or `ngrok` (your ngrok account). `--local` stays this Wi-Fi only and skips the relay or tunnel.

`bula receive` asks for what is missing: the words and the PIN, only the PIN for a link that holds the words, or the passphrase for a token. For Magic Wormhole there is no public address: `bula receive --words "six words in order" --pin 123456`. Prefer prompts to `--words`, `--pin`, and `--passphrase`, which end up in your shell history. It prints the ID that the sender sees for this computer, then the TLS hop in sections (key exchange, certificate, PQC Secure, CNSA 2.0), and signs off when it ends. With `--follow` it stays connected and downloads files as the sender adds them. It never replaces a file: a second `a.txt` becomes `a (2).txt`.

Errors say what failed, why, and how to fix it. `bula tunnel status` prints a warning when a named hostname is invalid, would be nested under the cloudflared login domain, or would not be covered by Cloudflare's free certificate. `bula share` stops with that same reason instead of creating the nested DNS name.
