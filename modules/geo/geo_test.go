// modules/geo/geo_test.go
// Tests for redaction, validation and the JSON round-trip.
// Dependencies: standard library only (same package).

package geo

import "testing"

func fullInfo() GeoInfo {
	return GeoInfo{
		Success: true, IP: "8.8.8.8", Type: "IPv4", Continent: "North America",
		Country: "United States", CountryCode: "US", Region: "California",
		RegionCode: "CA", City: "Mountain View", Latitude: 37.386, Longitude: -122.084,
		IsEU: false, Postal: "94035", CallingCode: "1", Capital: "Washington D.C.",
		ASN: "AS15169", Org: "Google LLC", ISP: "Google LLC",
		Timezone:   Timezone{ID: "America/Los_Angeles", Abbr: "PDT", Offset: -25200},
		Connection: Connection{ASN: 15169, Org: "Google LLC", ISP: "Google LLC", Domain: "google.com"},
	}
}

func TestRedactWithoutGeoKeepsIPAndConnection(t *testing.T) {
	got := fullInfo().Redact(false)
	if got.IP != "8.8.8.8" || got.ASN != "AS15169" || got.Org != "Google LLC" {
		t.Errorf("IP/ASN/org must survive redaction: %+v", got)
	}
	if got.Connection.ASN != 15169 || got.Connection.Org != "Google LLC" {
		t.Errorf("connection must survive redaction: %+v", got.Connection)
	}
	if got.City != "" || got.Country != "" || got.CountryCode != "" || got.Region != "" ||
		got.RegionCode != "" || got.Postal != "" || got.CallingCode != "" || got.Capital != "" ||
		got.Continent != "" || got.Type != "" || got.Latitude != 0 || got.Longitude != 0 ||
		got.IsEU || got.Timezone != (Timezone{}) {
		t.Errorf("precise fields must be zeroed: %+v", got)
	}
	// The receiver is a value: the original is untouched.
	if fullInfo().City == "" {
		t.Fatal("fixture broken")
	}
}

func TestRedactWithGeoIsIdentity(t *testing.T) {
	in := fullInfo()
	if got := in.Redact(true); got != in {
		t.Errorf("Redact(true) changed the value: %+v", got)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	in := fullInfo()
	payload, err := in.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	out, err := UnmarshalGeoInfo([]byte(payload))
	if err != nil {
		t.Fatalf("UnmarshalGeoInfo: %v", err)
	}
	if out != in {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", out, in)
	}
}

func TestValidate(t *testing.T) {
	if err := fullInfo().Validate(); err != nil {
		t.Errorf("valid info rejected: %v", err)
	}
	bad := fullInfo()
	bad.Success = false
	bad.Message = "Reserved IP"
	if err := bad.Validate(); err == nil || err.Error() != "geo: lookup unsuccessful: Reserved IP" {
		t.Errorf("unsuccessful: %v", err)
	}
	noIP := fullInfo()
	noIP.IP = ""
	if err := noIP.Validate(); err == nil || err.Error() != "geo: empty ip" {
		t.Errorf("empty ip: %v", err)
	}
}
