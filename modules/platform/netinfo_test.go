// modules/platform/netinfo_test.go
// Tests of ListInterfaces against the interfaces of the test host.
// Run by make test; depends only on the standard library.

package platform

import (
	"context"
	"testing"
)

func TestListInterfaces(t *testing.T) {
	got, err := ListInterfaces(context.Background())
	if err != nil {
		t.Fatalf("ListInterfaces: %v", err)
	}
	if len(got) == 0 {
		t.Skip("the host reports no interfaces")
	}
	for _, i := range got {
		if i.Name == "" {
			t.Errorf("interface without name: %+v", i)
		}
	}
}

func TestListInterfacesCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ListInterfaces(ctx); err == nil {
		t.Fatal("want an error for a canceled context")
	}
}
