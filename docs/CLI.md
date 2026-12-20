<!-- docs/CLI.md -->
<!-- Reference of the sentinel command line tool: subcommands, output formats, --since values and exit codes. -->
<!-- For end users and scripts; covers the commands of Phase 6. -->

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
| `report` | A Markdown or JSON document with status, probes, events and usage. |
| `ping <host>` | One-shot ICMP probe. Does not use the store. |

Other subcommands (devices, wol, geo, daemon, tui) arrive in later phases; see Rules.md for the full planned set.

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
