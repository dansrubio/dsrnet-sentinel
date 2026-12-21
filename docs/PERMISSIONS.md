<!-- docs/PERMISSIONS.md -->
<!-- Privileges needed by network probes, LAN discovery and the systemd user service. -->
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

## What not to do

- Do not run `sentineld` as root.
- Do not `chown` the database or its directory to root: `sentineld` is the only
  writer and runs as you, and `sentinel` opens the database read-only.
- Do not install the unit system-wide: it is per-user by design.
