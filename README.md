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

## What it does

- **Traffic monitoring** — per-interface rx/tx rates from `/proc/net/dev`,
  virtual interface filtering, flapping detection, history.
- **Connectivity diagnostics** — ICMP ping (with TCP fallback), DNS resolution
  timing, HTTP(S) checks, route/gateway inspection.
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
