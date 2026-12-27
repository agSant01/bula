# Security

How to start a share: [usage.md](usage.md). To report a vulnerability: [SECURITY.md](../SECURITY.md). FIPS 140-3 module v1.26.0, CMVP #5581; the certificate covers the module: [fips.md](fips.md).

Shares are download-only. The origin allows `GET`, `HEAD`, and `POST` to sign in and to sign off, and rejects writes and path escape.

With a tunnel, the origin binds `127.0.0.1`. Without one (`--local`, or when the UI cannot start the tunnel), it binds this machine's private LAN address so a phone on the same network can reach it. It never binds all interfaces, and falls back to `127.0.0.1` when there is no private LAN address.

The LAN origin uses a self-signed certificate, so browsers show a warning. Accepting it means trusting the network: an attacker who can intercept LAN traffic could serve a fake page and read what you type and download. Use Bula-to-Bula or a tunnel on networks you do not trust.

## Signing in

The sender picks one of two join modes when the share starts. Both have a QR. The difference is security.

### Words and PIN

Six random words and a six-digit PIN.

- The words come from a list of 7772, which gives 77 bits. Each device turns them into keys with PBKDF2-SHA384 (210,000 rounds, random salt per share) and HKDF. One key proves the device knows the words. The other encrypts the files. Neither the words nor the file key is ever sent.
- The PIN is checked only when the words are right, but it is **not sent in the body**. The client sends `proof` and a one-time `pinProof` tied to a `nonce` from `GET /hello`. After 10 wrong PINs, counted across all devices, nobody new can sign in until the host makes a new PIN. A new PIN signs off every connected Bula and browser; they must enter the new PIN. Someone who only finds the address cannot cause the lock.
- The QR code and link hold the words after `#`, which browsers do not send. The page moves them out of the address at once, so they stay out of the browser history.

Send the PIN another way than the link when you can. The link alone does not open the share.

The words are the join secret: they make the proof and the file key. The PIN is a second gate, so a leaked link still does not open the share. It is not mixed into the file key, and the digits never go on the wire.

#### Words and PIN unlock on the wire

```mermaid
sequenceDiagram
  participant B as Browser
  participant O as Share origin

  B->>O: GET /hello
  O-->>B: {"mode":"phone-join","salt":"<hex>","nonce":"<hex>"}
  Note over B: PBKDF2(words, salt)<br/>proof = HKDF(..., "bula-auth")<br/>pinProof = HMAC(pinKey, nonce ‖ pin)
  B->>O: POST /unlock {"proof":"<hex>","pinProof":"<hex>","nonce":"<hex>"}
  Note over O: check proof,<br/>recompute pinProof with stored PIN,<br/>burn nonce, return session id
  O-->>B: 200 {"session":"<hex>","device":"…"}
  Note over B: each API call: X-Bula-Session, X-Bula-Seq,<br/>X-Bula-Mac = HMAC(requestKey, v1‖session‖seq‖…)
  B->>O: GET /files + signed headers → sealed ciphertext
  Note over B: decrypt with FileKey locally
```

Words never appear in these requests. The six-digit PIN never appears either; a tunnel that logs bodies sees `pinProof` and `nonce`, not the digits.

### Token and passphrase

A token and a passphrase, for when the two can travel separately.

- The token holds the share's address and a random 256-bit secret. The passphrase is 15 random characters, 75 bits. The keys come from both together, with the same PBKDF2 and HKDF steps as the words, so neither half is enough.
- Neither half is ever sent to the share. There is no PIN and no lock, because the proof already covers the passphrase and it is too long to guess.
- The QR code and link hold the token after `#`. The passphrase is never in the QR code, the link, the token, or the token file.

Someone who gets only the token still has to guess the passphrase. Someone who gets both can open the share, so send them through different channels.

### Both

- The browser page keeps what it needs to decrypt in that tab's session storage, so a reload does not ask again. Closing the tab clears it.
- Sessions end when the device signs off, or after 30 minutes without contact. Signing off in the browser also clears that tab's session storage.
- Every Bula install has a lasting instance ID, two words and four digits, stored in the data folder. It is shown in the window and by `bula doctor`. It is also the short id in the ML-DSA certificate URI SAN (`bula://id/<instance>`). It is not a secret and gives no access.
- Native Bula-to-Bula also has a long-lived ML-DSA-87 identity. The pin is SHA-384 of that public key. The sender sees each recipient's identity when they connect as Bula; native receive sees the sender's. It is not a login. `bula doctor --rotate-identity` (or Settings → Identity) generates a new key and cert. A live share keeps the identity it started with until it stops. The previous fingerprint still matches for one hour so in-flight pins do not break. After that, old fingerprints stop matching.
- On macOS, Keychain items for this identity (the wrap key, and any cert or key Bula stores) are named and described as Bula / BULA so they are identifiable in Keychain Access.
- Every sign-in also gets a random device ID in the same form. It only helps the sender tell devices apart. Recipients see their own ID and the sender, not other devices. It is not a secret, gives no access, and says nothing about who holds the device.
- Live chat is a private thread between the sender and one recipient. Other people on the share cannot read it, and they never see other device IDs in chat.
- Anyone who has the address can see which of the two ways a share uses.

## What a tunnel provider can see

File names, sizes, and contents are AES-256-GCM encrypted before they reach the tunnel. The provider sees addresses, timing, how much data moves, the proof, pinProof, and session traffic—not the words, the PIN digits, or file keys. To use the proof it would have to guess the words, or both the token and the passphrase.

The provider also delivers the web page. One that actively changed the page could read what people type and the part of the link after `#`. Receiving with Bula instead of a browser avoids this.

ngrok's default `ngrok http` terminates TLS in ngrok's cloud. Same class as a Cloudflare public hostname: they can see paths, proof, pinProof, and signed session headers (`X-Bula-Session`, `X-Bula-Seq`, `X-Bula-Mac`), not the PIN digits. Mnemonic encryption still covers files.

## Magic Wormhole splice

The hop to `transit.magic-wormhole.io:4001` (or your helper) is plaintext TCP. The volunteer helper is not an authenticated hop. The relay sees both IPs, byte counts, duration, and the 32-byte rendezvous token. It cannot read Bula TLS or mnemonic ciphertext. The relay token and the TLS PSK are HKDF-SHA384 of a PBKDF2 master of the share phrase (not the raw phrase), with different labels (`bula-transit-relay` vs `bula-tls-psk`), so seeing the token does not yield the PSK. After `ok`, client and server prove distinct tags; echoing the client tag fails. The receiving Bula pins the sender's ML-DSA fingerprint from `/peer`. This path is two native Bula processes, one pair, not a phone browser.

## Files

Files can be added and removed while a share is live, and only listed files can be opened, by random ID. Links inside shared folders are refused. Removing a file stops new downloads of it. A file that was already downloaded cannot be taken back.

## Bula-to-Bula

The receiving Bula signs in at the web address with the words and PIN, or with the token and passphrase. It then gets the direct address and the sender's identity fingerprint, encrypted with the file key, so nobody without the words or the token can substitute another computer. If a direct connection is not possible, it uses the web address.

The high-assurance native path is TLS 1.3 over TCP: ML-KEM-1024, ML-DSA-87, and AES-256-GCM-SHA384. QUIC may still be offered as a fallback. QUIC 1-RTT uses the same algorithms; QUIC Initial packets are AES-128-GCM per RFC 9001, so QUIC is not CNSA 2.0. Bula does not claim otherwise.

The browser path stays TLS 1.3 with hybrid PQC. `X25519MLKEM768` is allowed only as an RFC 10024 hybrid so current Android browsers can download. That path is not CNSA 2.0.

The receive page, the Desktop app, and `bula receive` have a **See my connection** view. It keeps key agreement and the certificate in separate sections: TLS version, cipher, negotiated group, whether this client took the server's preferred group, certificate, **PQC Secure**, and **CNSA 2.0**. While `bula share` runs, type `connection` for the same view.

## PQC Secure and CNSA 2.0

**PQC Secure** means this hop used a post-quantum-safe key agreement, such as the `X25519MLKEM768` hybrid. Recorded traffic is much harder to decrypt later with a quantum computer. That is the same kind of check as Cloudflare Radar’s browser post-quantum test (Chrome 131+ / Firefox 132+): it looks at key agreement only. It does not mean every algorithm in the connection is NSA CNSA 2.0.

**CNSA 2.0** is NSA’s full suite for National Security Systems, with specific sizes: ML-KEM-1024, ML-DSA-87, AES-256-GCM, SHA-384, and TLS 1.3. A connection can be PQC Secure on key exchange and still not CNSA 2.0 if it uses ML-KEM-768, a classical P-384 certificate, AES-128 on QUIC Initial, or TLS that ends at Cloudflare or ngrok with other choices.

The website path is hybrid PQC so current browsers can download. Native Bula-to-Bula over TLS 1.3 TCP is the CNSA-shaped path.

Direct Bula-to-Bula over TLS 1.3 TCP is the more secure path.
