// modules/tui/model_test.go
// Integration tests driving the model with teatest key sequences.
// Depends on charmbracelet/x/exp/teatest and modules/store fixtures.

package tui

import (
	"bytes"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"

	"github.com/dansrubio/dsrnet-sentinel/modules/store"
)

func sendKey(tm *teatest.TestModel, r rune) {
	tm.Send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
}

func waitForText(t *testing.T, tm *teatest.TestModel, want string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(),
		func(b []byte) bool { return bytes.Contains(b, []byte(want)) },
		teatest.WithDuration(3*time.Second))
}

func newTestProgramModel(t *testing.T, path string, now time.Time) (Model, *store.Store) {
	t.Helper()
	st := openTestReader(t, path)
	m, err := NewModel(Options{
		Reader:   st.Reader(),
		Clock:    func() time.Time { return now },
		Interval: time.Hour, // loads only on Init; no ticker churn during the test
		Window:   24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	return m, st
}

func TestModelTabsAndQuit(t *testing.T) {
	now := testNow()
	m, _ := newTestProgramModel(t, seedStore(t, now), now)

	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40))
	waitForText(t, tm, "Summary")

	sendKey(tm, '2')
	waitForText(t, tm, "IFACE")

	sendKey(tm, '3')
	waitForText(t, tm, "TARGET")

	sendKey(tm, '4')
	waitForText(t, tm, "aa:bb:cc:dd:ee:ff")

	sendKey(tm, '5')
	waitForText(t, tm, "Projection (month end):")

	sendKey(tm, '6')
	waitForText(t, tm, "Open events:")

	sendKey(tm, '?')
	waitForText(t, tm, "TUI — help")

	sendKey(tm, '?')
	sendKey(tm, 'q')
	tm.WaitFinished(t, teatest.WithFinalTimeout(3*time.Second))

	if _, ok := tm.FinalModel(t).(Model); !ok {
		t.Errorf("FinalModel type = %T, want tui.Model", tm.FinalModel(t))
	}
}

func TestModelEmptyStore(t *testing.T) {
	now := testNow()
	m, _ := newTestProgramModel(t, emptyStorePath(t), now)

	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40))
	waitForText(t, tm, "no metrics yet")

	sendKey(tm, '2')
	waitForText(t, tm, "no interface rate data")

	sendKey(tm, 'q')
	tm.WaitFinished(t, teatest.WithFinalTimeout(3*time.Second))
}

func TestNewModelDefaultsAndValidation(t *testing.T) {
	if _, err := NewModel(Options{}); err == nil {
		t.Error("NewModel without Reader: err = nil, want error")
	}

	now := testNow()
	st := openTestReader(t, emptyStorePath(t))
	m, err := NewModel(Options{Reader: st.Reader()})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	if m.interval != defaultTickInterval {
		t.Errorf("interval = %v, want %v", m.interval, defaultTickInterval)
	}
	if m.window != defaultAlertsWindow {
		t.Errorf("window = %v, want %v", m.window, defaultAlertsWindow)
	}
	if m.clock == nil {
		t.Error("clock = nil, want time.Now")
	}
	_ = now
}
