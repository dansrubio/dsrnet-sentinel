// modules/platform/platform_linux_test.go
// Tests for the Linux directories and capability detection.
// Run by developers and CI on Linux; depends on modules/platform.

//go:build linux

package platform

import "testing"

func TestNewLinuxPaths(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "relative") // ignored
	t.Setenv("XDG_CACHE_HOME", "/var/c")

	got, err := newLinuxPaths()
	if err != nil {
		t.Fatal(err)
	}
	want := staticPaths{
		config: "/home/u/.config/dsrnet-sentinel",
		data:   "/home/u/.local/share/dsrnet-sentinel",
		cache:  "/var/c/dsrnet-sentinel",
	}
	if got != want {
		t.Errorf("paths = %+v, want %+v", got, want)
	}
}

func TestLinuxCapabilities(t *testing.T) {
	installed := map[string]bool{"ip": true, "systemctl": true}
	got := linuxCapabilities(linuxHost{
		euid:       1000,
		gids:       []int{1000},
		pingRange:  "0\t2147483647\n",
		status:     "Name:\tx\nCapEff:\t0000000000000000\n",
		runtimeDir: "/run/user/1000",
		has:        func(c string) bool { return installed[c] },
	})
	want := Capabilities{
		ICMPUDP: true, ICMPTCP: true, ARPNoRoot: true,
		DNS: true, HTTP: true, ServiceMgr: true, Platform: "linux",
	}
	if got != want {
		t.Errorf("caps = %+v, want %+v", got, want)
	}
}

func TestHasNetRaw(t *testing.T) {
	tests := []struct {
		euid   int
		status string
		want   bool
	}{
		{1000, "CapEff:\t0000000000002000\n", true},
		{0, "CapEff:\t0000000000000000\n", false},
		{0, "", true},
		{1000, "", false},
	}
	for _, tt := range tests {
		if got := hasNetRaw(tt.euid, tt.status); got != tt.want {
			t.Errorf("hasNetRaw(%d, %q) = %v, want %v", tt.euid, tt.status, got, tt.want)
		}
	}
}

func TestPingGroupAllows(t *testing.T) {
	tests := []struct {
		content string
		gids    []int
		want    bool
	}{
		{"1 0\n", []int{0, 1000}, false}, // kernel default: nobody
		{"100 200", []int{5, 150}, true},
		{"100 200", []int{99, 201}, false},
		{"", []int{0}, false},
		{"a b", []int{0}, false},
	}
	for _, tt := range tests {
		if got := pingGroupAllows(tt.content, tt.gids); got != tt.want {
			t.Errorf("pingGroupAllows(%q, %v) = %v, want %v", tt.content, tt.gids, got, tt.want)
		}
	}
}
