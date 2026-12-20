// modules/geo/geo.go
// GeoInfo is the normalised geolocation record returned by providers.
// Dependencies: standard library only.

package geo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Timezone describes the time zone reported for an IP address.
type Timezone struct {
	ID        string `json:"id"`
	Abbr      string `json:"abbr"`
	IsDST     bool   `json:"is_dst"`
	Offset    int    `json:"offset"`
	UTCOffset string `json:"utc_offset"`
}

// Connection describes the ASN and organisation behind an IP address.
type Connection struct {
	ASN    int    `json:"asn"`
	Org    string `json:"org"`
	ISP    string `json:"isp"`
	Domain string `json:"domain"`
}

// GeoInfo is the geolocation of one IP address. Success is false when the
// provider could not resolve the address; Message then explains why.
type GeoInfo struct {
	Success     bool       `json:"success"`
	Message     string     `json:"message,omitempty"`
	IP          string     `json:"ip"`
	Type        string     `json:"type"`
	Continent   string     `json:"continent"`
	Country     string     `json:"country"`
	CountryCode string     `json:"country_code"`
	Region      string     `json:"region"`
	RegionCode  string     `json:"region_code"`
	City        string     `json:"city"`
	Latitude    float64    `json:"latitude"`
	Longitude   float64    `json:"longitude"`
	IsEU        bool       `json:"is_eu"`
	Postal      string     `json:"postal"`
	CallingCode string     `json:"calling_code"`
	Capital     string     `json:"capital"`
	ASN         string     `json:"asn"`
	Org         string     `json:"org"`
	ISP         string     `json:"isp"`
	Timezone    Timezone   `json:"timezone"`
	Connection  Connection `json:"connection"`
}

// Redact returns a copy of g with the precise-location fields removed,
// unless allowGeo is true. The IP address and the connection/ASN data are
// always kept, so a public-IP-only lookup still identifies the network.
func (g GeoInfo) Redact(allowGeo bool) GeoInfo {
	if allowGeo {
		return g
	}
	out := g
	out.Type = ""
	out.Continent = ""
	out.Country = ""
	out.CountryCode = ""
	out.Region = ""
	out.RegionCode = ""
	out.City = ""
	out.Latitude = 0
	out.Longitude = 0
	out.IsEU = false
	out.Postal = ""
	out.CallingCode = ""
	out.Capital = ""
	out.Timezone = Timezone{}
	return out
}

// Validate reports why g cannot be used: an unsuccessful lookup or a
// missing IP address.
func (g GeoInfo) Validate() error {
	if !g.Success {
		msg := g.Message
		if msg == "" {
			msg = "provider reported failure"
		}
		return fmt.Errorf("geo: lookup unsuccessful: %s", msg)
	}
	if strings.TrimSpace(g.IP) == "" {
		return fmt.Errorf("geo: empty ip")
	}
	return nil
}

// JSON returns the compact JSON encoding stored in the geo cache.
func (g GeoInfo) JSON() (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(g); err != nil {
		return "", fmt.Errorf("geo: encode info: %w", err)
	}
	return strings.TrimSpace(buf.String()), nil
}

// UnmarshalGeoInfo parses a payload produced by JSON (or a provider).
func UnmarshalGeoInfo(data []byte) (GeoInfo, error) {
	var g GeoInfo
	if err := json.Unmarshal(data, &g); err != nil {
		return GeoInfo{}, fmt.Errorf("geo: decode info: %w", err)
	}
	return g, nil
}
