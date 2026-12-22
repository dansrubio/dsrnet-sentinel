// modules/platform/deviceinfo_linux_test.go
// Fixture tests for the avahi-browse model parser (no network).
// Run by developers and CI on Linux; depends on modules/platform.

//go:build linux

package platform

import "testing"

func TestParseAvahiBrowse(t *testing.T) {
	data := []byte("+;eth0;IPv4;Unresolved;_http._tcp;local\n" +
		"=;eth0;IPv4;Living\\032Room\\032TV;_airplay._tcp;local;tv.local;192.168.1.50;7000;" +
		"\"model=Living\\032Room\\032TV;md=AppleTV6,2\"\n" +
		"=;eth0;IPv4;Printer;_ipp._tcp;local;printer.local;192.168.1.60;631;" +
		"\"ty=Brother\\032HL-2270DW\"\n" +
		"=;eth0;IPv4;Phone;_http._tcp;local;phone.local;10.0.0.2;80;\"model=Pixel\"\n")
	got := parseAvahiBrowse(data, []string{"192.168.1.50", "192.168.1.60"})
	if len(got) != 2 {
		t.Fatalf("parseAvahiBrowse = %+v, want 2 entries", got)
	}
	if got["192.168.1.50"].Model != "Living Room TV" {
		t.Errorf("TV model = %q", got["192.168.1.50"].Model)
	}
	if got["192.168.1.60"].Model != "Brother HL-2270DW" {
		t.Errorf("printer model = %q", got["192.168.1.60"].Model)
	}
	if _, ok := got["10.0.0.2"]; ok {
		t.Errorf("unrequested IP included: %+v", got)
	}
}

func TestAvahiModelKeysAndEscapes(t *testing.T) {
	cases := []struct {
		name string
		txt  string
		want string
	}{
		{"md fallback", `"fn=Living\032Room md=TV-4K ty=TV"`, "TV-4K"},
		{"ty before usb_mdl", `"ty=Printer usb_mdl=USB-1"`, "Printer"},
		{"escaped separator", `"md=Model\;Pro"`, "Model;Pro"},
		{"empty", `""`, ""},
		{"no model key", `"fn=Box path=/api"`, ""},
	}
	for _, tc := range cases {
		if got := avahiModel(tc.txt); got != tc.want {
			t.Errorf("%s: avahiModel(%q) = %q, want %q", tc.name, tc.txt, got, tc.want)
		}
	}
}

func TestUnescapeAvahi(t *testing.T) {
	if got := unescapeAvahi(`A\032B\044C\\D`); got != "A B,C\\D" {
		t.Errorf("unescapeAvahi = %q", got)
	}
}
