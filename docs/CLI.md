<!-- docs/CLI.md -->
<!-- Reference of the sentinel command line tool: subcommands, output formats, --since values and exit codes. -->
<!-- For end users and scripts; covers every sentinel command. -->

# sentinel CLI

`sentinel` reads the telemetry that the `sentineld` daemon stores on this machine and runs one-shot probes. It opens the SQLite store **read-only** and never writes to it. Start `sentineld` first so there is data to show.

```
sentinel [--config <config.toml>] [--format auto|table|json|csv] <command>
sentinel --version
```

| Command | What it does |
| --- | --- |
| `status` | Summary of the last observed network state. |
| `speed` | Latest rx/tx rate per interface. |
| `events` | List the events recorded by the daemon. |
| `usage` | Bytes received and sent per interface, for the current day or month. |
| `stats` | Historical traffic, probes and events in minute, hour or day buckets. |
| `report` | A Markdown or JSON document with status, probes, events and usage. |
| `ping <host>` | One-shot ICMP probe. Does not use the store. |
| `devices` | Devices present in the most recent LAN scans. See [LAN.md](LAN.md). |
| `wol <mac>` | Send a Wake-on-LAN magic packet. Does not use the store. |
| `geo [ip]` | Geolocation of the public IP (or of the given IP). See [PRIVACY.md](PRIVACY.md). |
| `tui` | Interactive, read-only terminal UI with six tabs. See [TUI.md](TUI.md). |
| `gui` | Open the native desktop GUI (`dsrnet-sentinel-app`). |
| `daemon` | Install, uninstall or inspect the `sentineld` systemd user unit. |

The `daemon` group manages the service, while `tui` and `gui` open the optional
interfaces; both read the store read-only.

## Global flags

- `--config <path>`: use this `config.toml` instead of the one in the XDG configuration directory (`~/.config/dsrnet-sentinel`). A missing or invalid file is an error (exit 3).
- `--format auto|table|json|csv`: output format, case-insensitive. Default `auto`.

## Output formats

| Format | Output |
| --- | --- |
| `auto` | `table` when stdout is a terminal, `json` in a pipe or a file. |
| `table` | Aligned columns with a header line. |
| `json` | Indented JSON. Times are RFC 3339 in UTC. |
| `csv` | A header line and one record per row. |

```sh
sentinel speed                    # table on a terminal
sentinel speed | jq .             # JSON in a pipe
sentinel speed --format csv > speed.csv
sentinel status --format json
```

Table and CSV show the main columns of each command; JSON carries the complete data. With `--format json`, errors on stderr are `{"error": "..."}`; otherwise they are `error: ...`.

## status

```sh
sentinel status
sentinel status --format json
```

Shows each interface's latest rate (bytes per second) in table and CSV. JSON adds the latest result of each ping target, `events_24h`, `events_open`, `last_metric_at` and `last_event_at`.

`daemon_stale` is `true` when the newest metric is older than five sample intervals (30 s if the interval is not configured), which usually means `sentineld` is not running. In table and CSV a warning goes to stderr.

## speed

```sh
sentinel speed
sentinel speed --iface eth0
sentinel speed --window 15m --format csv
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `--iface` | all | Show only this interface. |
| `--window` | `5m` | How far back to look for samples (Go duration, such as `90s` or `1h`). |

## events

```sh
sentinel events --since 24h
sentinel events --type internet_down --open
sentinel events --severity critical --since 2026-12-01 --until 2026-12-15
sentinel events --format csv --since 1h
```

| Flag | Meaning |
| --- | --- |
| `--type` | Only events of this type. |
| `--severity` | `info`, `warning`, `error` or `critical`. |
| `--since`, `--until` | Time bounds on the start of the event; `--until` is exclusive. |
| `--open` | Only events that have not ended. |
| `--limit` | Show the most recent N events that match (default 100, 0 = all). |

Events are listed oldest first. Open events show `open` in the ENDED column and `null` as `ended_at` in JSON.

### --since and --until values

| Value | Meaning |
| --- | --- |
| `30s`, `30m`, `24h`, `7d`, `2w` | That long before now. Units: `s`, `m`, `h`, `d`, `w` (a week is 7 days). Zero, negative values and other units are rejected. |
| `2026-12-19T10:00:00Z` | An RFC 3339 timestamp. |
| `2026-12-19T10:00:00+02:00` | An RFC 3339 timestamp with an offset, converted to UTC. |
| `2026-12-19` | A date: midnight UTC. |
| empty | No bound. |

## usage

```sh
sentinel usage --period day
sentinel usage --period month --iface eth0 --format json
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `--period` | `day` | `day` is the current UTC day; `month` is the current UTC month. |
| `--iface` | all | Show only this interface. |

Usage comes from the cumulative `rx_bytes` and `tx_bytes` counters that `sentineld` stores: it is the sum of the increases between consecutive samples. There is one row per interface and day (for `month`, only the days that have data), and `COMPLETE` is `false` for a day that is not over. The table and CSV show exact byte counts; JSON adds `total_rx_bytes` and `total_tx_bytes`.

Limits to know about:

- A counter that goes down (a reboot) is a reset: that decrease is skipped, and so is the traffic between the last sample before the reset and the first one after it.
- The first sample of the period has no earlier sample in it to compare with, so the traffic between the last sample of the previous period and that one is not counted.

Exits with code 2 when there is no usage data in the period.

## report

```sh
sentinel report --output markdown > report.md
sentinel report --output json --window 168h
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `--output` | `markdown` | `markdown` or `json`. |
| `--window` | `24h` | How far back the events section looks. Use `168h` for a week: `7*24h` is not valid. |

The report has a summary (generation time, store path, schema version, and whether the daemon is stale: the newest metric is more than 30 s old), the latest rate of each interface, the latest result of each probe target, the events of the window grouped by type, the usage of the current day and month, and a projection of the month's usage to its end (spent so far divided by the days elapsed, times the days in the month).

`--output` is independent of the global `--format`: the report ignores `--format`, and `--output` does not change how other commands print. In JSON, field names are snake_case and times are RFC 3339 in UTC.

Exits with code 2 when the store has no metrics and no events.

## ping

```sh
sentinel ping 1.1.1.1
sentinel ping --count 5 example.com --format json
```

Sends `--count` echo requests (default 3, at least 1) and prints the summary: sent, received, loss, minimum, mean and maximum round-trip time, jitter and the method used.

The command exits 0 even when every packet is lost: it worked, the network did not answer. Check `loss_percent`. It exits 4 only when the probe could not be attempted, for example when the name does not resolve or ICMP is not permitted for this user (see [PERMISSIONS.md](PERMISSIONS.md)).

## devices

```sh
sentinel devices
sentinel devices --iface eth0 --since 15m --format json
```

Lists the devices seen in the LAN scans that `sentineld` stored recently: for each MAC address, the newest `device_present` sample decides whether the device is present, together with its IP address, interface, hostname and vendor. Results are sorted by MAC address. See [LAN.md](LAN.md) for how discovery works.

| Flag | Default | Meaning |
| --- | --- | --- |
| `--iface` | all | Show only devices seen on this interface. |
| `--since` | `5m` | How far back to look for samples (Go duration, such as `90s` or `1h`; it must be greater than zero). |

Exits with code 2 when the store has no LAN data, or no device is present in the window. Requires the daemon to run with `[lan].enabled = true`.

## wol

```sh
sentinel wol aa:bb:cc:dd:ee:ff
sentinel wol aa-bb-cc-dd-ee-ff --broadcast 192.168.1.255 --format json
```

Sends a Wake-on-LAN magic packet (102 bytes: six `0xFF` bytes followed by sixteen copies of the MAC address) over UDP. The MAC address accepts colon, hyphen or bare twelve-hex-digit forms, in any case. It does not use the store or the configuration file. See [LAN.md](LAN.md) for router and BIOS notes.

| Flag | Default | Meaning |
| --- | --- | --- |
| `--broadcast` | `255.255.255.255` | Broadcast address to send the packet to. |
| `--port` | `9` | UDP port (the conventional WoL ports are 7 and 9; range 1-65535). |

Exits with code 1 for an invalid MAC address or port, and 4 when the packet could not be sent. In JSON the result carries `mac`, `broadcast`, `port` and `sent`.

## geo

```sh
sentinel geo
sentinel geo 8.8.8.8
sentinel geo --live
sentinel geo --ip 8.8.8.8 --format json
```

Shows the geolocation of the public IP of this connection, or of the given IP address (`--ip` wins over the positional argument). Lookups go to the ipwho.is API and are cached by the daemon in the store; the cached answer is used unless `--live` forces a fresh lookup. The command itself never writes the cache: only `sentineld` does. Results are redacted according to `[privacy]` before they are cached or shown — see [PRIVACY.md](PRIVACY.md).

| Flag | Default | Meaning |
| --- | --- | --- |
| `--ip` | positional or own public IP | IP address to look up. |
| `--live` | off | Bypass the cache and query the provider directly, without opening the store. |

Exits with code 1 when both `privacy.geo` and `privacy.public_ip` are off. With a cache miss and no store (the default mode), it exits 2 when the store file does not exist yet. Provider failures exit 4.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | OK. |
| 1 | Generic error: bad flag or value, unreadable store, unknown command. |
| 2 | No data: the store is missing or empty, or the filter or period has no rows. |
| 3 | Invalid configuration. |
| 4 | Network error: the probe could not be attempted. |

```sh
sentinel events --type this_does_not_exist; echo $?   # 2
sentinel --config /nonexistent.toml status; echo $?    # 3
```

## stats

```sh
sentinel stats --granularity hour --window 24h
sentinel stats --granularity minute --window 1h --format json
sentinel stats --granularity day --window 720h --format csv > stats.csv
```

Summarizes the store in minute, hour or day buckets over the last window:
interface traffic, ping/DNS/HTTP probes, events, per-interface and
per-destination breakdowns and peaks.

| Flag | Default | Meaning |
| --- | --- | --- |
| `--granularity` | `hour` | Bucket size: `minute`, `hour` or `day`. |
| `--window` | `24h` | How far back the history goes; must be positive and an exact multiple of one bucket. At most 1000 buckets. |

The window ends at the end of the current UTC bucket, so the last bucket may be
incomplete. `--format table` prints one compact row per bucket (columns: START,
END, COMPLETE, RX, TX, RX_MAX, TX_MAX, PING, PING_OK, PING_AVG_MS, DNS, DNS_OK,
DNS_AVG_MS, HTTP, HTTP_OK, HTTP_AVG_MS, EVENTS). `--format csv` writes the same
full bucket columns as the app's CSV export, and `--format json` writes the
complete snapshot with breakdowns and peaks.

Exits with code 2 when the window has no traffic, probe samples or events.
Invalid `--granularity` or `--window` values exit 1.

## gui

```sh
sentinel gui
sentinel gui --config /path/to/config.toml
```

Finds the native desktop app `dsrnet-sentinel-app` next to the `sentinel`
binary, then in `PATH`, and runs it in the foreground until the window closes.
`--config` is forwarded to the app; `--format` is ignored. The app is a separate
optional binary built with `make app` (GTK 4 and CGO) and opens the store
read-only — see [INSTALL.md](INSTALL.md).

Exits 1 when the app binary is not found (build it with `make app`) or fails to
launch.

## tui

```sh
sentinel tui
sentinel tui --interval 5s --window 6h
```

Opens a full-screen terminal UI over the same read-only store. Tabs: Summary, Network, Diagnostics, Devices, Usage, Alerts. `--format` is ignored. Full description in [TUI.md](TUI.md).

Keys: `tab`/`shift+tab` next/previous tab, `1`-`6` jump to a tab, `↑`/`↓` or `j`/`k` scroll, `r` refresh now, `?` help, `q` or `ctrl+c` quit.

- `--interval <duration>`: refresh period. Default `2s`; must be greater than 0 and at most `60s`.
- `--window <duration>`: window of the recent events in the Alerts tab. Default `24h`; must be greater than 0.

An invalid flag exits 1; a store that does not exist exits 2.

## daemon

```sh
sentinel daemon install
sentinel daemon install --print-unit
sentinel daemon install --dry-run --binary ~/.local/bin/sentineld
sentinel daemon uninstall
sentinel daemon uninstall --purge
sentinel daemon status --format json
```

Manages the `systemd --user` unit that keeps `sentineld` running. It requires systemd; without it, run `sentineld --foreground` manually. None of these commands reads the configuration or opens the store, and none needs root.

### daemon install

Writes `~/.config/systemd/user/sentineld.service`, runs `systemctl --user daemon-reload` and `systemctl --user enable --now sentineld.service`. Running it twice is safe.

- `--binary <path>`: the `sentineld` binary. Default: next to the running `sentinel` (symlinks resolved), then in `PATH`. Without either, it fails with exit 1.
- `--print-unit`: print the unit file to stdout and exit 0, without writing anything or running `systemctl`. If no binary is found, `ExecStart` shows the placeholder `<path-to-sentineld>`.
- `--dry-run`: print the file it would write, the `systemctl` commands it would run and the unit content; do nothing.

After a successful install it prints `unit_path`, `installed`, `enabled`, `running`, `linger_enabled` and `config_exists`, plus a hint (`linger_hint`, `config_hint`) when linger is off or there is no `config.toml`. Linger is only reported, never enabled: run `loginctl enable-linger $USER` yourself to keep the service running after logout.

If `systemctl enable --now` fails, the unit file stays written; fix the problem and run the command again.

### daemon uninstall

Stops and disables the service, removes the user unit and reloads systemd. It succeeds when nothing is installed.

- `--purge`: also delete the database (`telemetry.db`, `telemetry.db-shm`, `telemetry.db-wal` in the data directory) and the cache directory. The configuration file is never deleted.

It prints `unit_removed`, `db_removed`, `cache_removed`, `purged` and the list `removed_paths`.

### daemon status

Prints `installed`, `enabled`, `running`, `detail`, `linger_enabled`, `unit_path`, `config_exists`, `config_path`, `db_exists` and `db_path`. A unit counts as installed if it is in `~/.config/systemd/user/` or in `/usr/lib/systemd/user/` (where packages put it).

It is a query: it exits 0 when the unit is not installed and also on a system without systemd, where `running` is `false` and `detail` is `systemd unavailable`.
