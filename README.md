<!-- README.md -->
<!-- English README for dsrnet-sentinel, a Linux network observability tool. -->
<!-- Cross-linked to README.es.md; keep both in sync. -->

# dsrnet-sentinel

[Español](README.es.md) · English

**dsrnet-sentinel** is a standalone network observability tool for Linux: a
background daemon that continuously collects metrics and evaluates alert
rules, a SQLite store that keeps history and events, and a CLI to query,
report and export.

It is a from-scratch redesign of the DMS plugin `dsr-network-analyzer`,
decoupled from any desktop shell. The UI is not the product; the engine is.

## Status

**Phases 0–10 complete (engine, native GUI, traffic analysis, diagnostics,
Wi-Fi, security, statistics, optimisation and stability, interactivity and
user experience, themes and customisation, illustrated themes and About
polish).** The daemon, CLI and desktop application work with real data.
Phase 9 added five brightness-ordered theme bases with automatic system mode,
17 accent palettes, extra interface options, process charts by
RAM/CPU/network/disk with hover highlighting, About cards with Instagram and
the avatar easter egg. Phase 10 repaired the About link and social buttons
(`GtkLinkButton` styling), gave the 13 pop-culture extra themes embedded
royalty-free wallpapers with transparency gradients and Cairo motifs, retired
Terminal, added Dark Souls, Metal Gear, Call of Duty and Assassin's Creed, and
made colours across themes more solid and vibrant.

## What it does

- **Traffic monitoring** — per-interface rx/tx rates from `/proc/net/dev`,
  virtual interface filtering, flapping detection, history.
- **Connectivity diagnostics** — ICMP ping (with TCP fallback), DNS resolution
  timing, HTTP(S) checks, route/gateway inspection.
- **Interactive diagnostics** — ping, traceroute/tracepath, DNS lookup, whois,
  TCP port scanner (explicit authorization required), IP/geo lookup, speed
  test, SSL/TLS checker and HTTP headers from the desktop app, with background
  execution and copyable results.
- **Wi-Fi analysis** — wireless link status (SSID, BSSID, channel, frequency,
  signal, security, rate) and nearby network scans via `iw`, with an `nmcli`
  fallback; availability depends on hardware and permissions.
- **Security monitor** — classifies open sockets (listening, inbound,
  outbound, local) and raises heuristic observations with explicit reasons;
  never presents suspicions as confirmed threats.
- **Historical statistics** — minute/hour/day buckets of interface traffic and
  probe results, per-interface and per-destination (IP/host/URL) breakdowns,
  peaks, event counts and CSV/JSON export from the app and `sentinel stats`.
  Historical per-application and transport-protocol traffic is not persisted;
  the live Connections, Security, Packets and Protocols pages cover it.
- **LAN discovery** — ARP scanning with graceful fallbacks (`ip neigh`,
  `/proc/net/arp`), device appeared/disappeared events, Wake-on-LAN.
- **Event log** — discrete events with start/end, severity, labels,
  correlation and deduplication.
- **Alert engine** — declarative rules in TOML with cooldown and silence
  windows; pluggable notifiers (stdout, webhook, notify-send).
- **Usage accounting** — daily/monthly consumption per interface,
  projections, reboot-safe via `boot_id`.
- **Reports** — unified Markdown/JSON report; optional Prometheus `/metrics`.
- **Geo / public IP** — opt-in enrichment (disabled by default).
- **Operations** — `systemd --user` integration, foreground mode for
  containers, `CAP_NET_RAW`/`ping_group_range` documented alternatives.

## Architecture

Two core binaries share one set of packages; an optional third binary adds the
native desktop GUI:

| Binary                | Role                                                        |
|-----------------------|-------------------------------------------------------------|
| `sentineld`           | Daemon: collects metrics, evaluates rules, stores.          |
| `sentinel`            | CLI: queries, reports and exports.                          |
| `dsrnet-sentinel-app` | Optional GTK 4 desktop GUI (`make app`; CGO).               |

```text
modules/
  cmd/        entry points (sentinel, sentineld)
  domain/     core types, no I/O
  platform/   operating system access
  netdev/     interface traffic
  probe/      connectivity diagnostics
  diagnostics/ interactive network diagnostic tools
  security/   socket classification and explicit security observations
  stats/      historical statistics and CSV/JSON export
  devices/    LAN discovery
  store/      SQLite persistence
  alerts/     rules and notifiers
  usage/      consumption accounting
  report/     reports and export
  config/     configuration loading
  cmdutil/    helpers shared by the commands
  tui/        terminal interface
  dashboard/  shared read model for the GUIs
  app/        native GTK desktop GUI (make app; sentinel gui)
pkg/          public packages
docs/         documentation
scripts/      repository checks
testdata/     test fixtures
```

## Build from source

Requirements: Go 1.26 or later and GNU Make (Git Bash on Windows).
`make test` also needs a C compiler; `make app` needs GTK 4 development files
and a C compiler; `make lint` needs golangci-lint v2.

```bash
make build
./dist/sentinel
./dist/sentineld
```

| Target         | Action                              |
|----------------|-------------------------------------|
| `make build`   | Build both core binaries into `dist/`. |
| `make app`     | Build the native GUI app (needs GTK 4 dev files and CGO). |
| `make gui`     | Build everything and open the native GUI. |
| `make test`    | Run the tests with `-race`.         |
| `make vet`     | Run `go vet`.                       |
| `make lint`    | Run golangci-lint.                  |
| `make headers` | Check the file headers.             |
| `make clean`   | Remove `dist/`.                     |

The native GUI is **Network Inspector**, a separate optional binary
(`dist/dsrnet-sentinel-app`), built with CGO against GTK 4; the `sentinel`
and `sentineld` binaries stay `CGO_ENABLED=0`. Run it with `sentinel gui` or
launch the binary directly. Its sidebar is grouped into Monitoring (Overview,
Network, Connections, Devices, Processes, Routes, ARP / NDP cache, Statistics),
Traffic (Traffic, Packets, Protocols, PCAP), Analysis (Events, Security,
Diagnostics, Wi-Fi) and Application (Settings, About). It includes expandable
traffic and latency charts, grouped IP address cards with one-click copying,
device cards with a copy button and the model each device advertises via
UPnP/mDNS (vendor appears when `resolve_vendors` is enabled), live packet
capture and analysis
(`AF_PACKET` socket; needs root or `CAP_NET_RAW`), per-protocol statistics,
classic PCAP file management, and interactive diagnostics (ping,
traceroute/tracepath, DNS, whois, port scanner, IP lookup, speed test, TLS and
HTTP headers) with copyable results, IP lookup honouring `privacy.geo`, a
Wi-Fi page with current links and background network scanning, and a Security
page with socket classification and explicit observations. The Statistics page
shows minute/hour/day history with a traffic chart, per-interface and
per-destination breakdowns, peaks, an explicit note on the limits of persisted
data and CSV/JSON export. A single Settings page combines appearance, options, refresh and language:
five brightness-ordered bases (Light, Sepia, Gray, Dark and OLED pure black)
plus an Automatic mode that follows the desktop colour scheme, each with 17
accent palettes, true circular colour swatches and accent-highlighted selected
options. Extra options include compact density, reduced motion, chart fill,
start paused and refresh intervals of 1, 2, 5, 10 or 30 seconds. Network,
Processes and Traffic replace proportional bars with clear numeric values,
and the process page adds an interactive donut chart selectable by RAM, CPU,
network or disk with a side legend, while hovering a slice highlights the
matching process rows in the list; rows show CPU %, network and disk traffic.
Line charts use smooth curves with fixed fills and interactive hover/click-pin
callouts, and donuts highlight the hovered slice. Pages are rearranged around
the most useful blocks, with search filters for connections, processes,
routes, neighbours, devices, events, packets, protocols and Wi-Fi networks,
process sorting, one-click copy chips, a header pause/resume control and a
clear-buffer action. Protocols add a traffic donut chart with a side legend.
The About page shows a clipped rounded GitHub profile photo, homogeneous
GitHub, Telegram and Instagram cards, biography and feature cards; tapping the
developer's photo ten times spins it once and unlocks 13 illustrated
pop-culture themes (Matrix, Evangelion, Berserk, Naruto, One Piece, Cyberpunk,
Vaporwave, Dragon Ball, Zelda, Dark Souls, Metal Gear, Call of Duty and
Assassin's Creed). Each extra theme paints its bundled royalty-free wallpaper
behind translucent surfaces plus transparency gradients and procedural Cairo
motifs, both full-window and as an About banner; sources and licences are in
[asset credits](modules/app/assets/CREDITS.md). The interface speaks Spanish
and English, and preferences are saved in
`gui.json` next to `config.toml`. Snapshots and live host reads (sockets,
processes, routes, neighbours and Wi-Fi interfaces) run off the GTK thread and
in parallel with the store load so the interface stays responsive when switching
panels; a usage cache and a timestamp index keep periodic refreshes fast.
PCAP loading streams the file and keeps only the newest 500 frames in memory,
with each record capped at 1 MiB, so large captures cannot exhaust memory.
Wi-Fi scan results are guarded by a sequence check so stale callbacks are
ignored. Progress is tracked in `DEVELOPMENT_PROGRESS.md`.

Linux is the target platform. Windows binaries are built to keep the code
portable.

## Documentation

- [Project rules](rules.md)
- [Conventions](docs/CONVENTIONS.md)
- [Installation](docs/INSTALL.md)
- [Permissions](docs/PERMISSIONS.md)
- [CLI reference](docs/CLI.md)
- [Terminal UI](docs/TUI.md)
- [LAN discovery](docs/LAN.md)
- [Privacy](docs/PRIVACY.md)
- [Theme wallpaper credits](modules/app/assets/CREDITS.md)

## License

[MIT](LICENSE)
