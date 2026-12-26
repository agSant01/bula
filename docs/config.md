# Config

Default layout follows XDG.

- config: `$XDG_CONFIG_HOME/bula` or `~/.config/bula`
- settings: `~/.config/bula/config.json`
- named-tunnel ingress: `~/.config/bula/bula.yml` (Bula writes this; it is not `~/.cloudflared/oneflare.yml`)
- data/keys: `$XDG_DATA_HOME/bula` or `~/.local/share/bula`
- state/logs: `$XDG_STATE_HOME/bula` or `~/.local/state/bula`
- cache: `$XDG_CACHE_HOME/bula` or `~/.cache/bula`
- runtime/sockets: `$XDG_RUNTIME_DIR/bula` when set

A first run moves `~/.config/bulla` (and the other XDG `bulla` directories) to `bula` when the new path is empty.

Bulla does not create `~/.bulla` and does not auto-detect it.

To keep everything under one directory:

```sh
bula --home ~/.bulla doctor
BULLA_HOME=~/.bulla bula doctor
```

`--home` wins over `BULLA_HOME`. That override uses `$HOME_DIR/config`, `data`, `state`, `cache`, and `runtime`.

The native window Settings view reads and writes `config.json`. The CLI and the file stay available for developers.

`provider` is `cloudflare` by default. `p2p`, `wormhole`, and `ngrok` are opt-in. Settings for each live under `providers`:

- `providers.cloudflare` — `mode`, `name`, `hostname`, `binary`
- `providers.wormhole.helper` — transit helper, default `tcp:transit.magic-wormhole.io:4001` when Wormhole is selected and the field is empty
- `providers.ngrok` — `binary` (default `ngrok`) and optional `domain`

`bula doctor` prints the resolved paths and the source: `XDG`, `BULLA_HOME`, or `--home`.
