// modules/platform/systemd_unit.go
// Renders the systemd --user unit of sentineld and resolves the unit file paths.
// Used by the Linux service manager and by modules/cmd/sentinel; depends only on the standard library.

package platform

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"
)

// DefaultServiceName is the name of the daemon unit, without the ".service" suffix.
const DefaultServiceName = "sentineld"

// Defaults applied by RenderSystemdUnit to the zero-valued fields of a spec.
const (
	defaultDescription = "dsrnet-sentinel network observability daemon"
	defaultRestart     = "on-failure"
	defaultRestartSec  = 5
	defaultWantedBy    = "default.target"
	networkOnline      = "network-online.target"
)

// unitTemplate is the canonical unit. It ends with a single newline.
var unitTemplate = template.Must(template.New("unit").Funcs(template.FuncMap{
	"join": strings.Join,
}).Parse(`[Unit]
Description={{.Description}}
After={{join .After " "}}
Wants={{join .Wants " "}}

[Service]
Type=simple
ExecStart={{.ExecStart}} {{join .Args " "}}
Restart={{.Restart}}
RestartSec={{.RestartSec}}
StandardOutput=journal
StandardError=journal

[Install]
WantedBy={{.WantedBy}}
`))

// DefaultServiceSpec returns the spec of the sentineld user service for the
// binary at execStart.
func DefaultServiceSpec(execStart string) ServiceSpec {
	return ServiceSpec{
		Name:        DefaultServiceName,
		Description: defaultDescription,
		ExecStart:   execStart,
		Args:        []string{"--foreground"},
		After:       []string{networkOnline},
		Wants:       []string{networkOnline},
		Restart:     defaultRestart,
		RestartSec:  defaultRestartSec,
		WantedBy:    defaultWantedBy,
	}
}

// withDefaults returns a copy of s with every zero-valued field replaced by its default.
func (s ServiceSpec) withDefaults() ServiceSpec {
	if s.Name == "" {
		s.Name = DefaultServiceName
	}
	if s.Description == "" {
		s.Description = defaultDescription
	}
	if len(s.Args) == 0 {
		s.Args = []string{"--foreground"}
	}
	if len(s.After) == 0 {
		s.After = []string{networkOnline}
	}
	if len(s.Wants) == 0 {
		s.Wants = []string{networkOnline}
	}
	if s.Restart == "" {
		s.Restart = defaultRestart
	}
	if s.RestartSec == 0 {
		s.RestartSec = defaultRestartSec
	}
	if s.WantedBy == "" {
		s.WantedBy = defaultWantedBy
	}
	return s
}

// RenderSystemdUnit renders spec as a systemd unit file, filling the
// zero-valued fields with the defaults of DefaultServiceSpec. It ignores
// spec.UnitContent, which is the caller's override of this function.
func RenderSystemdUnit(spec ServiceSpec) string {
	spec = spec.withDefaults()
	// systemd splits ExecStart on spaces, so a path that contains one needs quotes.
	if strings.ContainsAny(spec.ExecStart, " \t") {
		spec.ExecStart = `"` + spec.ExecStart + `"`
	}
	var buf bytes.Buffer
	// The template and its data are fixed, so executing it cannot fail.
	if err := unitTemplate.Execute(&buf, spec); err != nil {
		panic(fmt.Sprintf("render systemd unit: %v", err))
	}
	return buf.String()
}

// UserUnitPath returns ~/.config/systemd/user/<name>.service, the file that
// "systemctl --user" reads. systemd fixes this location, so XDG_CONFIG_HOME is
// deliberately not used.
func UserUnitPath(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", fmt.Errorf("invalid service name %q", name)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home directory: %w", err)
	}
	return filepath.Join(home, ".config", "systemd", "user", name+".service"), nil
}

// SystemUnitPath returns /usr/lib/systemd/user/<name>.service, where packages
// ship the unit. It is only ever read.
func SystemUnitPath(name string) string {
	return path.Join("/usr/lib/systemd/user", name+".service")
}
