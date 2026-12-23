<!-- docs/INSTALL.md -->
<!-- Installation guide for dsrnet-sentinel: packages, release tarballs, building from source, systemd, uninstall. -->
<!-- For end users and packagers; the unit and the permissions are described in docs/systemd and PERMISSIONS.md. -->

# Installation

dsrnet-sentinel is two core programs: `sentineld`, the daemon that collects and
stores the data, and `sentinel`, the CLI that reads it. An optional third binary,
`dsrnet-sentinel-app`, adds a native GTK 4 desktop GUI (built separately). Nothing
needs root to run; root is only used below to copy files into system directories.

## 1. Requirements

- Linux, kernel 5.x or newer, on amd64 or arm64.
- systemd, only for the service path (`sentinel daemon install`). Without it, run
  `sentineld --foreground` yourself.
- Go 1.26 or newer (the version in `go.mod`), only to build from source.

Windows archives (zip) contain both core binaries, but the service commands are
Linux-only. The GTK 4 desktop GUI is Linux-only and is not included in packages or
archives; build it from source with `make app`.

## 2. Install from a package

Set the version you want and download the package for your system from the
[releases page](https://github.com/dansrubio/dsrnet-sentinel/releases). Use `arm64`
instead of `amd64` on ARM.

```sh
VER=0.1.0
BASE=https://github.com/dansrubio/dsrnet-sentinel/releases/download/v$VER
```

Debian, Ubuntu:

```sh
curl -LO $BASE/dsrnet-sentinel_${VER}_linux_amd64.deb
sudo apt install ./dsrnet-sentinel_${VER}_linux_amd64.deb
```

Fedora, RHEL and derivatives:

```sh
curl -LO $BASE/dsrnet-sentinel_${VER}_linux_amd64.rpm
sudo dnf install ./dsrnet-sentinel_${VER}_linux_amd64.rpm
```

Alpine:

```sh
curl -LO $BASE/dsrnet-sentinel_${VER}_linux_amd64.apk
sudo apk add --allow-untrusted ./dsrnet-sentinel_${VER}_linux_amd64.apk
```

Arch Linux:

```sh
curl -LO $BASE/dsrnet-sentinel_${VER}_linux_amd64.pkg.tar.zst
sudo pacman -U ./dsrnet-sentinel_${VER}_linux_amd64.pkg.tar.zst
```

The package installs `sentinel` and `sentineld` in `/usr/bin`, a reference systemd user
unit in `/usr/lib/systemd/user/sentineld.service`, and the license, README and
`example-config.toml` under `/usr/share`. Packages do not ship the optional desktop GUI.

Then, as your own user:

```sh
mkdir -p ~/.config/dsrnet-sentinel
cp /usr/share/doc/dsrnet-sentinel/example-config.toml ~/.config/dsrnet-sentinel/config.toml
# edit ~/.config/dsrnet-sentinel/config.toml
sentinel daemon install
sentinel daemon status
```

The configuration is optional: without it, the defaults are used.

## 3. Install from a release tarball

```sh
VER=0.1.0
curl -LO https://github.com/dansrubio/dsrnet-sentinel/releases/download/v$VER/dsrnet-sentinel_${VER}_linux_amd64.tar.gz
tar xzf dsrnet-sentinel_${VER}_linux_amd64.tar.gz
sudo install -Dm755 -t /usr/local/bin sentinel sentineld
mkdir -p ~/.config/dsrnet-sentinel
cp docs/example-config.toml ~/.config/dsrnet-sentinel/config.toml
sentinel daemon install
```

`sentinel daemon install` finds `sentineld` next to `sentinel` (or in `PATH`) and writes
a user unit that points to it, so the unit shipped in the tarball under `docs/systemd/`
is only a reference; do not copy it if you install the binaries outside `/usr/bin`.

To install without root, copy both binaries to `~/.local/bin` instead (and make sure
it is in your `PATH`).

## 4. Install from source

```sh
git clone https://github.com/dansrubio/dsrnet-sentinel.git
cd dsrnet-sentinel
make build
make install            # copies the binaries to ~/.local/bin
mkdir -p ~/.config/dsrnet-sentinel
cp docs/example-config.toml ~/.config/dsrnet-sentinel/config.toml
sentinel daemon install
```

`make install` warns if `~/.local/bin` is not in your `PATH`; it also copies
`dsrnet-sentinel-app` if it has been built. `make uninstall` removes the binaries;
it does not touch systemd.

### Native desktop GUI (optional)

The desktop application is a separate Linux-only binary built with CGO against
GTK 4. It needs the GTK 4 development files and a C compiler, which the core
binaries do not require (they stay `CGO_ENABLED=0`). On Debian or Ubuntu install
`libgtk-4-dev` and `build-essential`; on Fedora install `gtk4-devel` and `gcc`.

```sh
make app                # builds dist/dsrnet-sentinel-app
make install            # copies it to ~/.local/bin along with the core binaries
sentinel gui            # finds it next to sentinel or in PATH and opens it
```

`make gui` builds everything and opens the window in one step. The app opens the
store read-only and never starts `sentineld`; start the daemon first. Preferences
and the cached GitHub avatar live under your XDG config/cache directories. See
[PERMISSIONS.md](PERMISSIONS.md) for the optional capabilities used by packet
capture and Wi-Fi scanning.

`make install-systemd` is an alternative to `sentinel daemon install`: it copies the
reference unit to `~/.config/systemd/user/` with `ExecStart` pointing to `~/.local/bin`.
You then enable it yourself:

```sh
systemctl --user daemon-reload
systemctl --user enable --now sentineld.service
```

## 5. Start at boot and keep running after logout

`sentinel daemon install` writes the unit, enables it and starts it. A user service
only runs while you are logged in, unless *linger* is enabled for your user:

```sh
sentinel daemon install
loginctl enable-linger $USER      # keep running after logout and start at boot
systemctl --user status sentineld
journalctl --user -u sentineld -f
```

`sentinel daemon install` tells you if linger is off but never changes it. On some systems
`enable-linger` asks for authentication (polkit); on others you need `sudo loginctl enable-linger $USER`.
Everything else, including `systemctl --user`, must be run without sudo.

To see the unit without installing anything:

```sh
sentinel daemon install --print-unit
sentinel daemon install --dry-run
```

## 6. Verify

Give the daemon a few seconds to take its first samples, then:

```sh
sentinel daemon status --format table
sentinel status --format table
sentinel speed --format table
sentinel tui
```

`sentinel status` exits with code 2 ("no data") until `sentineld` has written something.

## 7. Uninstall

```sh
sentinel daemon uninstall            # stop, disable and remove the user unit
sentinel daemon uninstall --purge    # also delete the database and the cache
```

`--purge` never deletes `~/.config/dsrnet-sentinel/config.toml`. Then remove the programs:

```sh
sudo apt remove dsrnet-sentinel       # Debian, Ubuntu
sudo dnf remove dsrnet-sentinel       # Fedora
sudo apk del dsrnet-sentinel          # Alpine
sudo pacman -R dsrnet-sentinel        # Arch
make uninstall                        # source install, from the repository
```

## 8. Troubleshooting

- `sentinel daemon status` says `systemd unavailable`: there is no `systemctl` on this
  system. Run `sentineld --foreground` from a terminal, a `tmux` session or your own init.
- The service does not start: `systemctl --user status sentineld` and
  `journalctl --user -u sentineld -e` show why. `Failed to connect to bus` means you are
  not in a systemd user session (for example, a plain `su` or a container).
- The service stops when you log out: enable linger (section 5).
- `sentineld binary not found`: pass `--binary /path/to/sentineld` to `sentinel daemon install`.
- `sentinel gui` says the GUI app was not found: build it with `make app` (needs GTK 4
  development files and a C compiler), then run `make install` or put
  `dsrnet-sentinel-app` next to `sentinel` or in `PATH`.
- Ping or LAN discovery fall back to weaker methods: see [PERMISSIONS.md](PERMISSIONS.md).

## 9. Packaging checks (for maintainers)

```sh
goreleaser check
goreleaser release --snapshot --clean --skip=publish
ls dist/*.deb dist/*.rpm dist/*.apk dist/*.pkg.tar.zst dist/*.tar.gz dist/*.zip
```

Smoke test on a Debian or Ubuntu machine:

```sh
sudo dpkg -i dist/dsrnet-sentinel_*_linux_amd64.deb
which sentinel sentineld
test -f /usr/lib/systemd/user/sentineld.service
sentinel daemon status --format json        # installed=true
sentinel daemon install
sentinel daemon status --format json        # installed=true, running=true
sentinel daemon uninstall --purge
systemctl --user status sentineld           # unit packaged by the system, stopped
```
