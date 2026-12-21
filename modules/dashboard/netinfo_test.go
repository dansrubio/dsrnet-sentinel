// modules/dashboard/netinfo_test.go
// Tests of the merge between stored rates and live interface configuration.
// Run by make test; depends on modules/domain.

package dashboard

import (
	"context"
	"errors"
	"testing"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

func TestAddInterfaceInfo(t *testing.T) {
	l := &Loader{ifaces: func(context.Context) ([]domain.InterfaceInfo, error) {
		return []domain.InterfaceInfo{{Name: "eth0", MTU: 1500}, {Name: "lo"}}, nil
	}}
	rows := []IfaceRow{{Iface: "eth0"}, {Iface: "gone0"}}
	l.addInterfaceInfo(context.Background(), rows)
	if rows[0].Info == nil || rows[0].Info.MTU != 1500 {
		t.Errorf("eth0 info = %+v, want MTU 1500", rows[0].Info)
	}
	if rows[1].Info != nil {
		t.Errorf("gone0 info = %+v, want nil", rows[1].Info)
	}
}

func TestAddInterfaceInfoError(t *testing.T) {
	l := &Loader{ifaces: func(context.Context) ([]domain.InterfaceInfo, error) {
		return nil, errors.New("boom")
	}}
	rows := []IfaceRow{{Iface: "eth0"}}
	l.addInterfaceInfo(context.Background(), rows)
	if rows[0].Info != nil {
		t.Errorf("info = %+v, want nil", rows[0].Info)
	}
}
