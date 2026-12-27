# Token and passphrase

How to use this join mode: [usage.md](usage.md).

The artifact you copy or save is a **token**. Screens say **Token**, **Copy token**, and **Save to a file**. The mode label is **Token and passphrase**. CLI: `--mode token-handoff`, `--token-file`, `bula.token`.

## Why it is a token

`internal/auth/token.go` encodes `bula1-` + base64url(32-byte secret || host). The holder never presents that string as an authorization blob. Both sides derive keys locally from `hex(secret) + ":" + passphrase` with PBKDF2-SHA384 (210,000) then HKDF. The share only sees the proof.

A Kerberos-style ticket is issued by an authority, usually encrypted for a service, and presented so the service can decrypt claims. This artifact is locally generated random key material plus a locator. That is a bearer capability token.

## Crypto

- Secret: 32 bytes from `crypto/rand` (256 bits).
- Passphrase: 15 Crockford-base32 characters (75 bits). `byte % 32` is unbiased because 256 is divisible by 32.
- Against token theft: 75-bit passphrase, stretched. This mode has no PIN lock.
- Against passphrase theft: 256-bit secret.
- Neither half is in the other. Passphrase is never in the QR, link, token, or token file.
- Wire prefix is `bula1-`. Existing `bulla1-…` files still parse.

## Compatibility

- `--mode ticket-handoff` still parses, and emits `token-handoff` on the wire.
- Host UI maps remembered `ticket-handoff` in config to `token-handoff`.

The long `bula1-…` string is the token.
