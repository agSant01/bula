# Tunnel providers

<img src="assets/icons/cloud.svg" width="18" alt=""> <img src="assets/icons/wifi.svg" width="18" alt=""> <img src="assets/icons/splice.svg" width="18" alt=""> <img src="assets/icons/ngrok.svg" width="18" alt="">

Pick a provider in the Desktop app or with `--provider` on the CLI. Recipients on a phone use the Web UI when the provider publishes HTTPS (cloudflared, ngrok, or P2P on this Wi-Fi). Walkthrough: [usage.md](usage.md).

`config.json` selects the provider. The default is still Cloudflare. Magic Wormhole and ngrok are opt-in.

```json
{
  "provider": "cloudflare",
  "providers": {
    "cloudflare": {
      "mode": "quick",
      "binary": "cloudflared"
    }
  }
}
```

A quick tunnel gets a long random address each time (`trycloudflare`). The window Settings view toggles that against a named tunnel and writes the same `config.json`. It also detects when cloudflared is not logged in and offers to run `cloudflared tunnel login`.

## Your own domain

A named tunnel gives a short address that stays the same. The domain must be in your Cloudflare account, and the free plan is enough. `cloudflared` must already be logged in (`cloudflared tunnel login`). Set `mode` to `named` and the hostname:

```json
{
  "tunnel": {
    "provider": "cloudflare",
    "cloudflare": {
      "mode": "named",
      "name": "bula",
      "hostname": "bula.example.com",
      "binary": "cloudflared"
    }
  }
}
```

On the first share, Bula creates a locally-managed tunnel with that `name` if it is missing, points the hostname at it, and writes a lasting ingress file at `~/.config/bula/bula.yml` (or `$BULA_HOME/config/bula.yml` with `--home`). Bula keeps that file in its own config directory and leaves other apps' cloudflared files alone. The origin URL in that file is rewritten each time a share starts. Stop sharing leaves the file in place.

`bula tunnel status` shows what is set. Bula starts and stops its own `cloudflared` with each share, so do not also run the Bula tunnel as a service, and run one share at a time on it. Use one name under the domain you chose in `cloudflared tunnel login`, because Cloudflare's free certificate covers `example.com` and `*.example.com` only. A nested name such as `a.b.example.com` is not covered. If the hostname is not under that domain, `cloudflared tunnel route dns` still succeeds and creates `hostname.yourdomain`, for example `share.example.net` becoming `share.example.net.example.com`. The Cloudflare dashboard then shows that the hostname is not covered by a certificate. Settings refuses an invalid or nested hostname, `bula tunnel status` prints a warning, and a named share does not start.

cloudflared itself does not warn for a named tunnel. `tunnel route dns` prints `Added CNAME …` even when it nested the name. Legacy `cloudflared tunnel --hostname` can refuse a nested name against the origin cert; named `tunnel run` does not. The “not covered by a certificate” text is from the Cloudflare DNS UI, not from cloudflared.

## Limits

cloudflared limits how many quick tunnels it gives out. It then refuses new ones with status 429, and some that do connect never get a DNS name. Bula checks for both. The Desktop app and `bula share` stop with an error. The limit can last longer than five minutes. A named tunnel does not use quick tunnels at all.

The tunnel is driven as a `cloudflared` child process. It is not embedded.

## Magic Wormhole (Bula to Bula)

Opt-in transit **splice** for two native Bula processes (`bula ui` / `bula share` ↔ `bula ui` / CLI). It is not `wormhole send`/`receive`, not SPAKE2, not the mailbox, and not a phone QR path. One transit token is one pair.

Both sides prefer the existing LAN path first (~2 seconds). If that connects, they never hit the relay. Otherwise each side TCP-connects to the helper, sends `please relay <64 hex> for side <16 hex>`, waits for `ok`, then starts Bula hybrid TLS with a PSK from a **different** HKDF label than the relay token. Both the token and the PSK are derived from a PBKDF2 master of the share phrase, not from the raw phrase. After `ok`, client and server use distinct verify tags; an echo of the client tag fails. The sender stays the HTTP origin; the receiving Go process multiplexes the live share protocol over the splice. The PIN stays on the sender.

Default helper: `tcp:transit.magic-wormhole.io:4001`. Override with `providers.wormhole.helper`. That public helper is volunteer best-effort and is not an authenticated hop. **Product bulk on it is against the operator's intent.** Self-host [magic-wormhole-transit-relay](https://github.com/magic-wormhole/magic-wormhole-transit-relay) for real use. The hop to `:4001` is plaintext TCP; the relay sees IPs, sizes, and timing. FIPS-mode / CNSA-shaped Bula TLS and files start after `ok`.

Phones use the Web UI, which needs Cloudflare, ngrok, or this Wi-Fi. Wormhole is Desktop app or CLI on both sides.

```json
{
  "provider": "wormhole",
  "providers": {
    "wormhole": {
      "helper": "tcp:transit.magic-wormhole.io:4001"
    }
  }
}
```

```sh
bula share --provider wormhole
bula receive --words "six words in order" --pin 123456
```

## ngrok

Cloudflare-shaped: a phone can open `https://…`, enter the PIN, and several people can stay on the live share. **You must bring your own ngrok account and binary.** Bula does not resell ngrok and does not hide that it is ngrok. It is not the default WAN path.

Default `ngrok http` terminates TLS in ngrok's cloud. It is not passthrough and not CNSA 2.0. They can see paths, proof, pinProof, and signed session headers, not the PIN digits. The mnemonic still covers file contents. Same trust class as Cloudflare public hostnames.

```json
{
  "provider": "ngrok",
  "providers": {
    "ngrok": {
      "binary": "ngrok",
      "domain": ""
    }
  }
}
```

```sh
bula share --provider ngrok
```

A later provider is a new module plus a config change. Share and auth code stay the same.
