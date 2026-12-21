// modules/app/text_es_test.go
// Tests for the Spanish display texts of the native GUI.
// Uses only the standard library; no window is opened.
package main

import (
	"testing"
	"time"
)

func TestRelativeES(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		ago  time.Duration
		want string
	}{
		{0, "ahora mismo"},
		{time.Second, "hace 1 segundo"},
		{45 * time.Second, "hace 45 segundos"},
		{time.Minute, "hace 1 minuto"},
		{7 * time.Minute, "hace 7 minutos"},
		{time.Hour, "hace 1 hora"},
		{5 * time.Hour, "hace 5 horas"},
		{24 * time.Hour, "hace 1 día"},
		{3 * 24 * time.Hour, "hace 3 días"},
	}
	for _, tc := range cases {
		if got := relativeES(now, now.Add(-tc.ago)); got != tc.want {
			t.Errorf("relativeES(-%v) = %q, want %q", tc.ago, got, tc.want)
		}
	}
}

func TestEventTitleES(t *testing.T) {
	cases := map[string]string{
		"internet_down":      "Sin conexión a internet",
		"device_appeared":    "Dispositivo detectado",
		"device_disappeared": "Dispositivo desconectado",
		"alta_latencia_x":    "alta_latencia_x",
	}
	for in, want := range cases {
		if got := eventTitleES(in); got != want {
			t.Errorf("eventTitleES(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecimalES(t *testing.T) {
	if got := decimalES(12.5); got != "12,5" {
		t.Errorf("decimalES(12.5) = %q, want %q", got, "12,5")
	}
}

func TestJoinNonEmpty(t *testing.T) {
	if got := joinNonEmpty(" · ", "a", "", "b"); got != "a · b" {
		t.Errorf("joinNonEmpty = %q, want %q", got, "a · b")
	}
}
