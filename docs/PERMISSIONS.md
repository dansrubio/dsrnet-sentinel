<!-- docs/PERMISSIONS.md -->
<!-- Privileges needed by network probes, LAN discovery, the desktop app and the systemd user service. -->
<!-- For end users and packagers; the installation steps are in INSTALL.md. -->

# Permissions

dsrnet-sentinel never requires root. Two optional kernel features decide how good
ICMP ping and LAN discovery are; without them the daemon falls back to weaker
methods and keeps working.

## ICMP ping without root

Three options, from best to simplest.

**Recommended: allow unprivileged ICMP sockets with `ping_group_range`.** The kernel
lets the groups inside the range open ICMP echo sockets. Temporary (until reboot):

```sh
sudo sysctl -w net.ipv4.ping_group_range="0 2147483647"
```

Persistent:

```sh
echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/99-dsrnet-sentinel.conf
sudo sysctl --system
```

Check it:

```sh
sysctl net.ipv4.ping_group_range
```

Many distributions already ship a range that includes every group.

**Alternative: give the binary `CAP_NET_RAW`.**

```sh
sudo setcap cap_net_raw+ep /usr/bin/sentineld
```

The capability is stored on the file, so it is lost when the file is replaced: after
a rebuild or a package upgrade, run it again. It suits package installs better than
`make install`.

**Fallback: do nothing.** The daemon then measures connectivity with a TCP connect
("TCP ping"). RTT and loss are less precise than with ICMP, but the events work.

## ARP / LAN discovery

Discovery tries, in order, `arp-scan`, `ip neigh` and `/proc/net/arp`.

- `arp-scan` needs `CAP_NET_RAW`. Either give it to the binary, or run without it:

  ```sh
  sudo setcap cap_net_raw+ep "$(command -v arp-scan)"
  ```

- Without `arp-scan`, the daemon falls back to `ip neigh`, which lists the devices
  the kernel already knows. It needs no privileges.
- `/proc/net/arp` is the last fallback; it needs no privileges either.

See [LAN.md](LAN.md) for what each method can and cannot see.

## Desktop application (`dsrnet-sentinel-app`)

The native GUI opens the store read-only and needs no root for its normal pages:
dashboard, statistics, traffic history, security summary, device tracking and
diagnostics are all read or requested as your user. It never starts or stops
`sentineld`. Two features are optional and may need extra capabilities:

- **Packet Analyzer live capture.** Capturing frames needs an `AF_PACKET` raw
  socket, so the app must run with root or `CAP_NET_RAW`. If the page reports a
  permission error, grant the capability to the app binary only:

  ```sh
  sudo setcap cap_net_raw+ep ~/.local/bin/dsrnet-sentinel-app
  ```

  The capability is stored on the file and is lost when the binary is rebuilt or
  replaced by an upgrade; run the command again afterwards. Avoid running the whole
  desktop session or the GUI as root. Loading and saving PCAP files and exporting
  CSV/JSON require only write permission on the paths you choose.

- **Wi-Fi analyzer.** Reading the current link runs `iw dev <iface> link`, which
  usually works without privileges when the interface is up. Scanning nearby
  networks runs `iw dev <iface> scan`, which needs `CAP_NET_ADMIN`/root, and falls
  back to `nmcli` when available. If NetworkManager is managing the adapter, prefer
  its polkit authorization (or granting `CAP_NET_ADMIN` to the app binary) over
  running the app as root. The page shows a clear message when the interface is
  down, missing, unsupported or not permitted.

Interactive diagnostics run on demand from the app as your user: ping uses
unprivileged ICMP when `ping_group_range` allows it, otherwise raw ICMP or a TCP
fallback; traceroute/tracepath use their external command-line tools when installed
(they may need raw-socket privileges); DNS, whois, HTTP/TLS checks and the speed
test open normal sockets; the port scanner uses TCP connect and requires the
authorization checkbox. IP lookup honours `privacy.geo`, and nothing is sent
until you run a tool. The About page downloads the developer's GitHub avatar from
github.com into your cache directory when needed (no account or telemetry is sent).

The app writes only user-owned files: `gui.json` in the XDG config directory,
the cached avatar under the XDG cache directory, and exported captures or data in
the folders you choose. See [PRIVACY.md](PRIVACY.md) for the network requests it
can make.

## systemd --user

- The service is a *user* unit: it runs as you, reads your `~/.config/dsrnet-sentinel`
  and writes your `~/.local/share/dsrnet-sentinel`. Installing it needs no root.
- Never run `sudo systemctl --user ...`: it talks to root's user manager, not yours.
- To keep the service running after you log out, enable linger:

  ```sh
  loginctl enable-linger $USER
  ```

  On some systems this asks for authentication through polkit; on others you must
  prefix it with `sudo`. `sentinel daemon install` only reports whether linger is on;
  it never enables it.

## HostPOS WiFi (hotspot administration)

HostPOS WiFi is optional and is the only part of the application that can write
system network configuration. Read-only inspection (capability detection,
device lists, statistics and diagnostics) works as a normal user whenever the
underlying tools can be queried. There are two real backends, detected and
reported honestly:

- **NetworkManager shared mode (no `hostapd`, no `sudo` required):** when
  `nmcli` is installed, NetworkManager is running, and polkit grants the local
  user `wifi.share.protected`, `settings.modify.system`, `settings.modify.own`
  and `network-control` (the distribution's NetworkManager wheel rule usually
  provides these), HostPOS creates its own profile named
  `hostpos-wifi-<adapter>` via direct `nmcli` argument arrays, brings it up,
  reads status/stations with `nmcli` + `iw`, and deletes only that profile on
  Stop. WPA2-PSK, SSID, channel/band, gateway/subnet, shared DHCP pool and lease
  are controlled by NetworkManager (which runs its own `dnsmasq` instance).
  Custom DNS servers are not applied in this mode (the system DNS is used and
  the UI warns about it), DHCP reservations are rejected, and WPA3, mixed,
  open, hidden SSID, dual band, widths above 20 MHz, fixed standard/TX power,
  client limits/timeouts, bandwidth limits and nftables access policy/client
  isolation require the optional hostapd path. Kicking a client with `iw
  station del` may still require administrator privileges.
- **Optional hostapd path (full features, requires root or passwordless
  `sudo -n`):** preferred automatically when `hostapd` is installed and
  `root`/`sudo -n` is available:
  - **Tools/services:** `hostapd` (and `hostapd_cli` for station control),
    `dnsmasq` for DHCP/DNS, `nft` from nftables for the access policy and
    internet-block tables, `tc` from iproute2 for bandwidth limits, `iw` and
    `ip` for wireless/interface inspection, and optionally `nmcli`.
  - **Files and state:** `/etc/hostapd/hostpos-wifi.conf`,
    `/etc/dnsmasq.d/hostpos-wifi.conf`, `/run/hostpos-hostapd.pid`,
    `/run/hostpos-wifi.json`, the `/run/hostapd` control socket, nftables tables
    `hostpos_wifi` and `hostpos_netctl`, and tc qdiscs on the selected adapter.
  - To enable the advanced path on Debian/Ubuntu, install the tools explicitly
    (`sudo apt install hostapd dnsmasq iproute2 nftables iw` — or the
    equivalent for your distribution) and either run HostPOS with the needed
    privileges or configure scoped `sudo -n` rules. HostPOS never changes
    polkit rules, sudoers or privileges by itself. Prefer limiting any
    passwordless sudo rule to the exact required binaries and reviewing it with
    `visudo -f /etc/sudoers.d/hostpos`.
- **Execution model:** commands are executed directly with argument arrays
  (never through a user-built shell string), inputs are validated first and
  failed applies roll back to the previous configuration. Hotspot data lives in
  the separate writable `hotspot.db` in the application data directory.
- **Abilities and current hardware:** the Diagnostics page shows the active
  backend, every tool/service, privileges and each feature state
  (`available`, `needs_config`, `needs_permissions`, `unsupported`,
  `unavailable`); the UI never fakes a successful start. On the current test
  host `wlan0` supports AP only on 2.4 GHz channels 1–11 (5 GHz is
  NoIR/disabled, no 11ax or simultaneous dual-band), and basic NetworkManager
  shared mode works without `hostapd` or passwordless `sudo`.
## What not to do

- Do not run `sentineld` as root.
- Do not `chown` the database or its directory to root: `sentineld` is the only
  writer and runs as you, and `sentinel` opens the database read-only.
- Do not install the unit system-wide: it is per-user by design.
