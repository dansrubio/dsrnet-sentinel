// modules/platform/netinfo.go
// ListInterfaces, the read of addresses, MAC, MTU and state of the interfaces.
// Used by the GUI app (modules/app); depends on modules/domain and the standard library.

package platform

import (
	"context"
	"fmt"
	"net"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

// ListInterfaces returns every network interface of the host, loopback and
// virtual ones included. It needs no privileges. An interface whose addresses
// cannot be read (for example because it has just been removed) is returned
// without them.
func ListInterfaces(ctx context.Context) ([]domain.InterfaceInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}
	gateways := defaultGateways()
	out := make([]domain.InterfaceInfo, 0, len(ifaces))
	for _, ifc := range ifaces {
		info := domain.InterfaceInfo{
			Name:     ifc.Name,
			Up:       ifc.Flags&net.FlagUp != 0,
			Running:  ifc.Flags&net.FlagRunning != 0,
			MAC:      ifc.HardwareAddr.String(),
			MTU:      ifc.MTU,
			Gateways: gateways[ifc.Name],
		}
		if addrs, err := ifc.Addrs(); err == nil {
			for _, a := range addrs {
				info.Addrs = append(info.Addrs, a.String())
			}
		}
		out = append(out, info)
	}
	return out, nil
}
