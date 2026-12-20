// modules/cmd/sentinel/wol.go
// The "sentinel wol" command: sends a Wake-on-LAN magic packet without touching the store.
// Usable by any user; depends on spf13/cobra, modules/cmdutil, modules/devices and the helpers in common.go.

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/cmdutil"
	"github.com/dansrubio/dsrnet-sentinel/modules/devices"
)

const (
	// wolTimeout bounds the whole send operation.
	wolTimeout = 3 * time.Second
	// defaultWolBroadcast is the limited broadcast address of the local network.
	defaultWolBroadcast = "255.255.255.255"
	// defaultWolPort is the conventional Wake-on-LAN UDP port.
	defaultWolPort = 9
)

type wolPayload struct {
	MAC       string `json:"mac"`
	Broadcast string `json:"broadcast"`
	Port      int    `json:"port"`
	Sent      bool   `json:"sent"`
}

func newWolCmd(_ *globalFlags) *cobra.Command {
	var broadcast string
	var port int
	cmd := &cobra.Command{
		Use:   "wol <mac>",
		Short: "Send a Wake-on-LAN magic packet to a MAC address.",
		Long: `Send a Wake-on-LAN magic packet (102 bytes over UDP) to the given MAC
address so a sleeping machine on the same network can wake up. The address may
be written aa:bb:cc:dd:ee:ff, aa-bb-cc-dd-ee-ff or aabbccddeeff.

It does not read or write the store and does not need sentineld. The target
machine, its network card and firmware must support Wake-on-LAN, and the packet
only reaches machines on the local network unless broadcast is pointed at the
subnet broadcast address.

Exits with code 4 when the packet could not be sent.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			mac, err := devices.ParseMAC(args[0])
			if err != nil {
				return exitErr(exitGeneric, err)
			}
			if port < 1 || port > 65535 {
				return exitErr(exitGeneric, fmt.Errorf("invalid --port %d (want 1-65535)", port))
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), wolTimeout)
			defer cancel()
			if err := devices.SendWoL(ctx, mac, broadcast, port); err != nil {
				return errNetwork(err)
			}

			payload := wolPayload{MAC: mac.String(), Broadcast: broadcast, Port: port, Sent: true}
			if format == cmdutil.FormatJSON {
				header := []string{"MAC", "BROADCAST", "PORT"}
				rows := [][]string{{payload.MAC, payload.Broadcast, fmt.Sprint(payload.Port)}}
				return render(cmd, format, header, rows, payload)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "sent magic packet to %s via %s:%d\n", mac.String(), broadcast, port); err != nil {
				return exitErr(exitGeneric, fmt.Errorf("write output: %w", err))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&broadcast, "broadcast", defaultWolBroadcast, "broadcast address the packet is sent to")
	cmd.Flags().IntVar(&port, "port", defaultWolPort, "UDP port the packet is sent to")
	return cmd
}
