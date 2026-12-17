// modules/platform/platform_linux.go
// Linux directories and capability detection.
// Used by registry_linux.go; depends only on the standard library.

//go:build linux

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// capNetRaw is the bit number of CAP_NET_RAW in the capability masks.
const capNetRaw = 13

// newLinuxPaths resolves the XDG directories of the current user.
func newLinuxPaths() (staticPaths, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return staticPaths{}, fmt.Errorf("config directory: %w", err)
	}
	data, err := xdgDir("XDG_DATA_HOME", ".local/share")
	if err != nil {
		return staticPaths{}, fmt.Errorf("data directory: %w", err)
	}
	cache, err := xdgDir("XDG_CACHE_HOME", ".cache")
	if err != nil {
		return staticPaths{}, fmt.Errorf("cache directory: %w", err)
	}
	return staticPaths{
		config: filepath.Join(config, appDir),
		data:   filepath.Join(data, appDir),
		cache:  filepath.Join(cache, appDir),
	}, nil
}

// xdgDir returns the value of env, or fallback under the home directory.
// Relative values are ignored, as the XDG specification requires.
func xdgDir(env, fallback string) (string, error) {
	if dir := os.Getenv(env); filepath.IsAbs(dir) {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home directory: %w", err)
	}
	return filepath.Join(home, fallback), nil
}

// linuxHost is the information that capability detection reads from the system.
type linuxHost struct {
	euid       int
	gids       []int
	pingRange  string // /proc/sys/net/ipv4/ping_group_range
	status     string // /proc/self/status
	runtimeDir string
	has        func(command string) bool
}

func currentLinuxHost() linuxHost {
	// A failed read leaves the value empty, which means "capability absent".
	pingRange, _ := os.ReadFile("/proc/sys/net/ipv4/ping_group_range")
	status, _ := os.ReadFile("/proc/self/status")
	groups, _ := os.Getgroups()
	return linuxHost{
		euid:       os.Geteuid(),
		gids:       append(groups, os.Getegid()),
		pingRange:  string(pingRange),
		status:     string(status),
		runtimeDir: os.Getenv("XDG_RUNTIME_DIR"),
		has: func(command string) bool {
			_, err := exec.LookPath(command)
			return err == nil
		},
	}
}

func linuxCapabilities(h linuxHost) Capabilities {
	return Capabilities{
		ICMPRaw:    hasNetRaw(h.euid, h.status),
		ICMPUDP:    pingGroupAllows(h.pingRange, h.gids),
		ICMPTCP:    true,
		ARP:        h.has("arp-scan"),
		ARPNoRoot:  h.has("ip"),
		DNS:        true,
		HTTP:       true,
		Notifier:   h.has("notify-send"),
		ServiceMgr: h.runtimeDir != "" && h.has("systemctl"),
		Platform:   "linux",
	}
}

// hasNetRaw reports whether the process may open raw sockets, from its
// effective capability mask. Without that mask it falls back to being root.
func hasNetRaw(euid int, status string) bool {
	for _, line := range strings.Split(status, "\n") {
		value, ok := strings.CutPrefix(line, "CapEff:")
		if !ok {
			continue
		}
		mask, err := strconv.ParseUint(strings.TrimSpace(value), 16, 64)
		return err == nil && mask&(1<<capNetRaw) != 0
	}
	return euid == 0
}

// pingGroupAllows reports whether any of gids is inside the "low high" range
// that the kernel allows to open unprivileged ICMP sockets.
func pingGroupAllows(content string, gids []int) bool {
	fields := strings.Fields(content)
	if len(fields) != 2 {
		return false
	}
	low, errLow := strconv.ParseInt(fields[0], 10, 64)
	high, errHigh := strconv.ParseInt(fields[1], 10, 64)
	if errLow != nil || errHigh != nil {
		return false
	}
	return slices.ContainsFunc(gids, func(gid int) bool {
		return int64(gid) >= low && int64(gid) <= high
	})
}
