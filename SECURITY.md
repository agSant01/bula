# Security policy

How shares work, join proofs, and LAN trust: [docs/security.md](docs/security.md).

FIPS-mode and CNSA-shaped TLS: [docs/fips.md](docs/fips.md). Bula uses the FIPS 140-3 Go Cryptographic Module **v1.26.0** in-process (`GOFIPS140=v1.26.0`), CMVP **#5581**. That validates the module. Bula the product is outside that certificate and is not a CNSA 2.0 validation.

## Reporting a vulnerability

Do not open a public issue for a security problem.

Use **GitHub Security Advisories** on [agSant01/bula](https://github.com/agSant01/bula/security/advisories/new) (Security → Report a vulnerability).

Please include the Bula version or git commit, `bula doctor` output (it does not print secrets), and steps to reproduce. Do not attach live share tokens, PINs, passphrases, or private keys.
