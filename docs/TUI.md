<!-- docs/TUI.md -->
<!-- Guide to the read-only terminal UI started by "sentinel tui": layout, tabs and keys. -->
<!-- For end users; see CLI.md for the flags and exit codes. -->

# Terminal UI

`sentinel tui` shows the last hours of network state from the local store. It is **read-only**: it never writes to the database and never starts `sentineld`. The store must already exist, so run `sentineld` first.

## Layout

```
dsrnet-sentinel  Summary  Network  Diagnostics  Devices  Usage  Alerts  ·  fresh 2s ago
┌──────────────────────────────────────────────────────────────────────┐
│  body of the active tab (scrollable)                                 │
└──────────────────────────────────────────────────────────────────────┘
tab: next · 1-6: jump · ↑↓: scroll · r: refresh · ?: help · q: quit
```

(Screenshot placeholder.) The header has the tab bar with the active tab highlighted and, on the right, `fresh <age>` when the newest metric is at most 30 s old, or `stale <age>` in red otherwise. With an empty store it shows `no metrics yet`. The footer lists the keys.

## Tabs

| Tab | Data |
| --- | --- |
| Summary | Time of the last metric, daemon fresh/stale, active interfaces, events in 24 h, open events, and the location when geo data is stored. |
| Network | Latest rx/tx rate (bytes per second) per interface. |
| Diagnostics | Latest ping result per target: ok, RTT, jitter and loss. |
| Devices | Devices currently present on the LAN (latest `device_present` per MAC). |
| Usage | Totals of the current day and month, and the month-end projection. |
| Alerts | Open events and recent events within `--window`. |

Every tab shows a short message instead of a blank screen when it has no data.

## Keys

| Key | Action |
| --- | --- |
| `tab` / `shift+tab` | Next / previous tab |
| `1`-`6` | Jump to a tab |
| `↑` `↓` / `j` `k` | Scroll the current tab |
| `r` | Refresh now |
| `?` | Toggle the help overlay |
| `q` / `ctrl+c` | Quit |

## Flags

`--interval` (default `2s`, up to `60s`) and `--window` (default `24h`). No configuration file option changes the TUI.

## Colors

Colors adapt to light and dark terminal backgrounds.
