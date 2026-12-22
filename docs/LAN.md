<!-- docs/LAN.md -->
<!-- LAN discovery, device presence, the device_new alert rule and Wake-on-LAN. -->
<!-- For end users; complements docs/CLI.md (devices, wol) and docs/example-config.toml. -->

# LAN discovery and Wake-on-LAN

`sentineld` can scan the local IPv4 network with ARP, remember which devices
are present, and alert when a new device appears. `sentinel devices` shows the
current picture from the stored data, and `sentinel wol <mac>` sends a
Wake-on-LAN magic packet to a known device.

## Enabling discovery

```toml
[lan]
enabled = true
scan_interval = "60s"
# interface = "eth0" # unset scans every interface
```

`enabled` defaults to `true` and `scan_interval` to `60s`; the interval must be
greater than zero and at most `1h`. Set `enabled = false` to turn discovery off.
Each scan stores one `device_present` sample per device found (value `1`; a
device that disappeared gets a final `0`), plus one `device_count` sample with
the total. The source of all of them is `lan`.

## How devices are found

On Linux the scanner tries, in order, stopping at the first method that works:

1. `arp-scan --localnet` — actively probes the local network. It usually needs
   root or `CAP_NET_RAW`, and it is the only method that reliably finds idle
   devices (see [PERMISSIONS.md](PERMISSIONS.md)).
2. `ip -j neigh show` — reads the kernel neighbour table with JSON output.
3. `/proc/net/arp` — reads the kernel ARP cache directly.

Methods 2 and 3 only see addresses the kernel already knows, so a quiet device
can be missing until it sends or receives traffic. All three are IPv4-only:
ARP does not cover IPv6 neighbour discovery.

Two privacy settings shape what is stored. With `privacy.resolve_hostnames`
the daemon resolves each new IP to a host name; with
`privacy.resolve_vendors` it keeps the vendor string reported by `arp-scan`.
Both are off by default.

Independently of those switches, the daemon asks each scanned IP for the model
it advertises on the LAN: it queries SSDP/UPnP descriptions and, on Linux, mDNS
services through `avahi-browse` when that tool is installed. The answer is kept
in the `model` label of `device_present` (cached by MAC and refreshed every few
scans); devices that advertise nothing simply omit it. The GUI shows it as
“Model” on the Devices page.

## Appearances, disappearances and `alerts`

Consecutive scans are compared by MAC address. A device that was not in the
previous scan generates a `device_appeared` event; one that is no longer found
generates `device_disappeared` and a final `device_present` sample of `0`. The
events carry the `mac`, `ip`, `iface`, `hostname` and `vendor` labels where
known.

**The first scan after every daemon start never generates events.** There is
no previous scan to compare against, so every device already on the network
would look new. Seen devices are kept in memory only: restarting `sentineld`
forgets them, and the next first scan is silent again.

The `device_new` alert rule fires on every `device_appeared` event, limited by
the rule cooldown (per rule, not per device). It accepts only `name`,
`severity`, `cooldown` and `notifiers`, and it needs at least one notifier:

```toml
[[alerts.rules]]
name = "new-device"
type = "device_new"
severity = "warning"
cooldown = "15m"
notifiers = ["stdout"]
```

## `sentinel devices`

Shows each currently present device with its newest stored sample: MAC, IP,
interface, hostname, vendor and last-seen time, sorted by MAC. Use `--iface` to
filter by interface and `--since` (a Go duration such as `10m`, default `5m`)
to widen the window. It exits with code 2 when there is no LAN data yet.

## `sentinel wol <mac>`

```sh
sentinel wol aa:bb:cc:dd:ee:ff
sentinel wol aa-bb-cc-dd-ee-ff --broadcast 192.168.1.255 --port 9
```

Builds the 102-byte magic packet (six `0xFF` bytes followed by sixteen copies
of the MAC address) and sends it by UDP. The MAC accepts colon, hyphen and bare
twelve-hex-digit forms. Nothing confirms that the target woke up; check with
`sentinel devices` or `sentinel ping`.

Wake-on-LAN works only when all of these hold: Wake-on-LAN is enabled in the
target's BIOS/UEFI and network driver, the machine still has standby power,
and the packet can reach it — the limited broadcast `255.255.255.255` stays on
the local segment, while a subnet-directed broadcast such as
`192.168.1.255` needs `--broadcast` and a router that forwards directed
broadcasts (many do not, for security reasons). Exit code 1 means an invalid
MAC or port; 4 means the packet could not be sent.
