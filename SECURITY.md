# Security policy

How shares work, join proofs, and LAN trust: [docs/security.md](docs/security.md).

FIPS-mode and CNSA-shaped TLS: [docs/fips.md](docs/fips.md). Bula uses Go Cryptographic Module **v1.26.0** in-process (`GOFIPS140=v1.26.0`). That is **not** a CMVP-certified-module claim and **not** a CNSA 2.0 validation.

## Reporting a vulnerability

Do not open a public issue for a security problem.

Once this project has a GitHub remote, use **GitHub Security Advisories** on that repository (Security → Report a vulnerability). There is no public tracker and no invented reporting address until that remote exists.

Please include the Bula version or git commit, `bula doctor` output (it does not print secrets), and steps to reproduce. Do not attach live share tokens, PINs, passphrases, or private keys.
