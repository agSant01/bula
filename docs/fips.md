# FIPS build

Bulla refuses to start unless this is on. Usage: [usage.md](usage.md).

Go toolchain 1.27.5 and Go Cryptographic Module v1.26.0 are separate versions.

```sh
make build
```

A plain `go build` fails to link on purpose. In FIPS mode Go also offers AES-128, and `internal/crypto/suites.go` limits it to AES-256. That needs `-ldflags=-checklinkname=0`, which the Makefile passes. The same FIPS module and linker flag apply on Linux and Windows.

Do not use `GOFIPS140=certified` on Go 1.27.5. That alias still selects module v1.0.0, which has no ML-DSA. `bula doctor` reports `fips.enabled` for the in-process module. That is not a CMVP-certified-module claim.

Bulla refuses to start if FIPS mode is off, or if the linked module is below v1.26.0.
