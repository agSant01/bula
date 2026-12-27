# Architecture

Contributor notes for how a share is served. Everyday use: [usage.md](usage.md).

Bula shares files read-only. The host is the Desktop app or the CLI. Recipients join with another Bula or with the Web UI (the browser page the origin serves).

1. The host pins canonical paths and serves files by opaque IDs. The list can change while the share is live, and each change has a revision number.
2. Browsers and other Bulas ask for the next revision and the host holds the request until there is one. cloudflared quick tunnels do not carry server-sent events, so this is long polling.
3. Another Bula signs in at the HTTPS origin, then moves to direct TLS 1.3 over TCP (CNSA-shaped) when it can. QUIC remains a fallback; its Initial packets are AES-128-GCM (RFC 9001) and are not claimed as CNSA 2.0. Each install has a long-lived ML-DSA-87 identity. The pin is SHA-384 of the public key; a short id lives in the cert URI SAN. The sender sees each native recipient's identity; native receive sees the sender's. Rotate with `bula doctor --rotate-identity` or Settings. Previous pins match for one hour; after that, old fingerprints stop matching.
4. Live chat is one private thread per recipient with the sender. Recipients do not see other threads or other device IDs. The HTTPS `/chat` routes and the P2P `chat`/`say` ops both use that view.
5. An HTTPS origin serves the Web UI, on localhost behind a tunnel or on the LAN address with `--local`.
6. A tunnel provider can publish that origin. cloudflared is the default. ngrok is an opt-in Cloudflare-shaped path (phone HTTPS, many recipients) using the user's own ngrok account. Magic Wormhole is an opt-in 1:1 transit splice for two native Bula processes, not a phone path.

The tunnel layer is a small interface: `Start`, `Stop`, `PublicURL`. Switching `tunnel.provider` does not change share or auth code. Wormhole is not a tunnel URL; after `ok` the receiving Go process speaks the existing share protocol over HTTP/2 on the splice.
