// modules/platform/deviceinfo_test.go
// Fixture tests for the SSDP/UPnP model parsers (no network).
// Run by developers and CI; depends on modules/platform.

package platform

import "testing"

func TestParseSSDPLocation(t *testing.T) {
	valid := "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nlocation: http://192.168.1.1:5000/rootDesc.xml\r\n\r\n"
	if got := parseSSDPLocation([]byte(valid)); got != "http://192.168.1.1:5000/rootDesc.xml" {
		t.Errorf("parseSSDPLocation = %q", got)
	}
	if got := parseSSDPLocation([]byte("HTTP/1.1 404 Not Found\r\nLOCATION: http://x/\r\n")); got != "" {
		t.Errorf("non-200 location = %q, want empty", got)
	}
	if got := parseSSDPLocation([]byte("HTTP/1.1 200 OK\r\nLOCATION: ftp://x/\r\n")); got != "" {
		t.Errorf("non-http location = %q, want empty", got)
	}
	if got := parseSSDPLocation(nil); got != "" {
		t.Errorf("empty location = %q, want empty", got)
	}
}

func TestParseUPnPModel(t *testing.T) {
	root := []byte(`<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <device>
    <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
    <friendlyName>Router</friendlyName>
    <modelName>Archer C6</modelName>
    <modelNumber>v2</modelNumber>
    <deviceList><device><modelName>WANDevice</modelName></device></deviceList>
  </device>
</root>`)
	if got := parseUPnPModel(root); got != "Archer C6 (v2)" {
		t.Errorf("parseUPnPModel root = %q, want Archer C6 (v2)", got)
	}

	nested := []byte(`<root><device><friendlyName>Gateway</friendlyName>
<deviceList><device><modelName>MediaRenderer</modelName><modelNumber>M1</modelNumber></device></deviceList>
</device></root>`)
	if got := parseUPnPModel(nested); got != "MediaRenderer (M1)" {
		t.Errorf("parseUPnPModel nested = %q, want MediaRenderer (M1)", got)
	}

	sameNumber := []byte(`<root><device><modelName>LivingBox 2</modelName><modelNumber>2</modelNumber></device></root>`)
	if got := parseUPnPModel(sameNumber); got != "LivingBox 2" {
		t.Errorf("parseUPnPModel duplicate number = %q", got)
	}
	if got := parseUPnPModel([]byte("<root><device>")); got != "" {
		t.Errorf("invalid XML model = %q, want empty", got)
	}
}
