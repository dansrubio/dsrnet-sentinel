// modules/cmd/sentinel/geo.go
// The "sentinel geo" command: show the geolocation cached by sentineld, or look it up live.
// Usable by any user; depends on spf13/cobra, modules/geo and the helpers in common.go. It
// only reads the cache: sentineld is the only process that writes it.
package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/geo"
)

// geoPayload is the JSON form of a geo result.
type geoPayload struct {
	IP          string     `json:"ip"`
	City        string     `json:"city,omitempty"`
	Region      string     `json:"region,omitempty"`
	Country     string     `json:"country,omitempty"`
	CountryCode string     `json:"country_code,omitempty"`
	Postal      string     `json:"postal,omitempty"`
	Latitude    float64    `json:"latitude,omitempty"`
	Longitude   float64    `json:"longitude,omitempty"`
	Timezone    string     `json:"timezone,omitempty"`
	ASN         string     `json:"asn,omitempty"`
	Org         string     `json:"org,omitempty"`
	Cached      bool       `json:"cached"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

func newGeoCmd(g *globalFlags) *cobra.Command {
	var live bool
	var ipFlag string
	cmd := &cobra.Command{
		Use:   "geo [ip]",
		Short: "Show geolocation for an IP (the cache, or live with --live).",
		Long: `Show the geolocation of ip (or of this machine's public IP when ip is
omitted): the copy cached by sentineld, or a fresh lookup with --live. It is
read-only unless --live is given, and the live result is never cached: only
sentineld writes the cache.

The lookup needs privacy.public_ip or privacy.geo enabled in config.toml.
Fields hidden by that privacy setting are simply absent from the output.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			cfg, paths, err := loadConfigAndPaths(cmd, g)
			if err != nil {
				return err
			}
			if !cfg.Privacy.Geo && !cfg.Privacy.PublicIP {
				return exitErr(exitGeneric, errors.New(
					"geo lookup is disabled; enable privacy.public_ip or privacy.geo in config.toml"))
			}

			ip := ""
			if len(args) == 1 {
				ip = strings.TrimSpace(args[0])
			}
			if ipFlag != "" {
				ip = strings.TrimSpace(ipFlag)
			}

			prov := geo.NewIPWhoisProvider(geo.Options{
				Timeout: cfg.Geo.Timeout.Std(),
				BaseURL: cfg.Geo.BaseURL,
			})

			var info geo.GeoInfo
			var cached bool
			var expiresAt *time.Time
			if live {
				fresh, lErr := prov.Lookup(cmd.Context(), ip)
				if lErr != nil {
					return errNetwork(lErr)
				}
				info, cached, expiresAt = fresh.Redact(cfg.Privacy.Geo), false, nil
			} else {
				st, oErr := openStoreReadOnly(cfg, paths)
				if oErr != nil {
					return oErr
				}
				defer closeStore(st)
				svc := geo.NewService(prov,
					geo.WithReader(st.Reader()),
					geo.WithAllowGeo(cfg.Privacy.Geo),
				)
				got, hit, exp, lErr := svc.LookupWithExpiry(cmd.Context(), ip)
				if lErr != nil {
					return errNetwork(lErr)
				}
				info, cached, expiresAt = got, hit, exp
			}

			payload := geoPayload{
				IP:          info.IP,
				City:        info.City,
				Region:      info.Region,
				Country:     info.Country,
				CountryCode: info.CountryCode,
				Postal:      info.Postal,
				Latitude:    info.Latitude,
				Longitude:   info.Longitude,
				Timezone:    info.Timezone.ID,
				ASN:         info.ASN,
				Org:         info.Org,
				Cached:      cached,
				ExpiresAt:   expiresAt,
			}
			rows := geoRows(payload)
			return render(cmd, format, []string{"FIELD", "VALUE"}, rows, payload)
		},
	}
	cmd.Flags().BoolVar(&live, "live", false, "look up now instead of reading the cache")
	cmd.Flags().StringVar(&ipFlag, "ip", "", "IP address to look up (overrides the positional argument)")
	return cmd
}

// geoRows renders the populated payload fields for table/CSV output. The
// cached flag is always shown: it tells whether the store answered.
func geoRows(p geoPayload) [][]string {
	rows := [][]string{{"ip", p.IP}}
	if p.City != "" {
		rows = append(rows, []string{"city", p.City})
	}
	if p.Region != "" {
		rows = append(rows, []string{"region", p.Region})
	}
	if p.Country != "" {
		rows = append(rows, []string{"country", p.Country})
	}
	if p.CountryCode != "" {
		rows = append(rows, []string{"country_code", p.CountryCode})
	}
	if p.Postal != "" {
		rows = append(rows, []string{"postal", p.Postal})
	}
	if p.Latitude != 0 {
		rows = append(rows, []string{"latitude", fmt.Sprint(p.Latitude)})
	}
	if p.Longitude != 0 {
		rows = append(rows, []string{"longitude", fmt.Sprint(p.Longitude)})
	}
	if p.Timezone != "" {
		rows = append(rows, []string{"timezone", p.Timezone})
	}
	if p.ASN != "" {
		rows = append(rows, []string{"asn", p.ASN})
	}
	if p.Org != "" {
		rows = append(rows, []string{"org", p.Org})
	}
	rows = append(rows, []string{"cached", fmt.Sprint(p.Cached)})
	if p.ExpiresAt != nil {
		rows = append(rows, []string{"expires_at", p.ExpiresAt.Format(time.RFC3339)})
	}
	return rows
}
