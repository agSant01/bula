# Config

The window Settings view writes this file. Walkthrough: [usage.md](usage.md).

Default layout follows XDG on macOS and Linux, and AppData on Windows.

- config: `$XDG_CONFIG_HOME/bula` or `~/.config/bula`; on Windows `%APPDATA%\bula`
- settings: `~/.config/bula/config.json`; on Windows `%APPDATA%\bula\config.json`
- named-tunnel ingress: `~/.config/bula/bula.yml` (Bula writes this; it is not `~/.cloudflared/oneflare.yml`); on Windows `%APPDATA%\bula\bula.yml`
- data/keys: `$XDG_DATA_HOME/bula` or `~/.local/share/bula`; on Windows `%LOCALAPPDATA%\bula\data`
- state/logs: `$XDG_STATE_HOME/bula` or `~/.local/state/bula`; on Windows `%LOCALAPPDATA%\bula\state`
- cache: `$XDG_CACHE_HOME/bula` or `~/.cache/bula`; on Windows `%LOCALAPPDATA%\bula\cache`
- runtime/sockets: `$XDG_RUNTIME_DIR/bula` when set; on Windows `%LOCALAPPDATA%\bula\runtime`

A first run moves `~/.config/bulla` (and the other XDG `bulla` directories) to `bula` when the new path is empty.

Bula does not create `~/.bula` and does not auto-detect it.

To keep everything under one directory:

```sh
bula --home ~/.bula doctor
BULA_HOME=~/.bula bula doctor
```

`--home` wins over `BULA_HOME`. `BULLA_HOME` still works if `BULA_HOME` is unset. That override uses `$HOME_DIR/config`, `data`, `state`, `cache`, and `runtime`.

The native window Settings view reads and writes `config.json`. The CLI and the file stay available for developers.

`mode` is the join mode: `phone-join` (Words and PIN, default) or `token-handoff` (Token and passphrase). Both use a QR. The difference is security. Wormhole forces Words and PIN and hides phone-browser join.

`provider` is `cloudflare` by default. `p2p`, `wormhole`, and `ngrok` are opt-in. Settings for each live under `providers`:

- `providers.cloudflare` — `mode`, `name`, `hostname`, `binary`
- `providers.wormhole.helper` — transit helper, default `tcp:transit.magic-wormhole.io:4001` when Wormhole is selected and the field is empty
- `providers.ngrok` — `binary` (default `ngrok`) and optional `domain`

`bula doctor` prints the resolved paths and the source: `XDG`, `AppData`, `BULA_HOME`, or `--home`.
