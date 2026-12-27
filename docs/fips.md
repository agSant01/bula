# FIPS build

Bula refuses to start unless this is on. Usage: [usage.md](usage.md).

Go toolchain 1.27.5 and Go Cryptographic Module v1.26.0 are separate versions. The module is FIPS 140-3 validated: CMVP [#5581](https://csrc.nist.gov/projects/cryptographic-module-validation-program/certificate/5581), overall Level 1. That certificate covers the module. Bula the product sits outside that certificate.

```sh
make build
```

A plain `go build` fails to link on purpose. In FIPS mode Go also offers AES-128, and `internal/crypto/suites.go` limits it to AES-256. That needs `-ldflags=-checklinkname=0`, which the Makefile passes. The same FIPS module and linker flag apply on Linux and Windows.

Build with `GOFIPS140=v1.26.0`. Do not use `GOFIPS140=certified` on Go 1.27.5. That alias still selects module v1.0.0, which has no ML-DSA. Starting with Go 1.28, `certified` selects v1.26.0. `bula doctor` reports `fips.enabled` and `fips.module` for the in-process module, and `fips.cmvp: 5581`.

Bula refuses to start if FIPS mode is off, or if the linked module is below v1.26.0.

Native TLS 1.3 over TCP is CNSA-shaped: AES-256-GCM-SHA384, ML-KEM-1024, ML-DSA-87. QUIC 1-RTT can use the same algorithms; QUIC Initial packets are AES-128-GCM per RFC 9001, so QUIC is not CNSA 2.0. The browser path is hybrid PQC (`X25519MLKEM768` and friends) so phones can download; that path is not CNSA 2.0. Phone decrypt uses Web Crypto, not this Go module.

**PQC Secure** on See my connection means post-quantum key agreement only. **CNSA 2.0** is the full NSA suite. A hop can be PQC Secure and still not CNSA 2.0. Details: [security.md](security.md#pqc-secure-and-cnsa-20).
