// modules/store/errors_test.go
// Tests that the sentinel errors survive wrapping with %w.
// Used by go test only; depends on modules/store and the standard library.

package store

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestSentinelErrorsAreWrapped(t *testing.T) {
	sentinels := map[string]error{
		"ErrNotFound":        ErrNotFound,
		"ErrReadOnly":        ErrReadOnly,
		"ErrSchemaTooNew":    ErrSchemaTooNew,
		"ErrMigrationFailed": ErrMigrationFailed,
	}
	for name, sentinel := range sentinels {
		t.Run(name, func(t *testing.T) {
			wrapped := fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", sentinel))
			if !errors.Is(wrapped, sentinel) {
				t.Errorf("errors.Is does not see %s through two levels of %%w", name)
			}
			if errors.Unwrap(fmt.Errorf("ctx: %w", sentinel)) != sentinel {
				t.Errorf("errors.Unwrap does not return %s", name)
			}
			if !strings.HasPrefix(sentinel.Error(), "store: ") {
				t.Errorf("message %q does not start with %q", sentinel.Error(), "store: ")
			}
			for otherName, other := range sentinels {
				if otherName != name && errors.Is(sentinel, other) {
					t.Errorf("%s must not match %s", name, otherName)
				}
			}
		})
	}
}
