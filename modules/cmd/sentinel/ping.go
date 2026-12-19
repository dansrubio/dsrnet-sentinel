// modules/cmd/sentinel/ping.go
// The "sentinel ping" command: one-shot ICMP probe of a host that does not touch the store.
// Usable by any user (needs ICMP permission on the host); depends on spf13/cobra, modules/domain, modules/platform and the helpers in common.go.

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dansrubio/dsrnet-sentinel/modules/platform"
)

const (
	defaultPingCount = 3
	// pingTimeoutBase is the time allowed on top of one second per request.
	// The pinger sends one request per second and then waits for the last reply.
	pingTimeoutBase = 10 * time.Second
)

type pingPayload struct {
	Target      string  `json:"target"`
	Sent        int     `json:"sent"`
	Received    int     `json:"received"`
	LossPercent float64 `json:"loss_percent"`
	RTTMinMS    float64 `json:"rtt_min_ms"`
	RTTMeanMS   float64 `json:"rtt_mean_ms"`
	RTTMaxMS    float64 `json:"rtt_max_ms"`
	JitterMS    float64 `json:"jitter_ms"`
	Method      string  `json:"method"`
}

// millis converts d to fractional milliseconds.
func millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func newPingCmd(_ *globalFlags) *cobra.Command {
	var count int
	cmd := &cobra.Command{
		Use:   "ping <host>",
		Short: "One-shot ICMP probe (does not read or write the store).",
		Long: `Send --count echo requests to host and print the summary. It does not read or
write the store and does not need sentineld.

The command succeeds (exit code 0) even when every packet is lost: it worked,
the network just did not answer. Look at loss_percent. It exits with code 4
only when the probe could not be attempted, for example because the host name
does not resolve or the system does not allow ICMP for this user.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, err := formatFor(cmd)
			if err != nil {
				return err
			}
			host := strings.TrimSpace(args[0])
			if host == "" {
				return exitErr(exitGeneric, errors.New("host must not be empty"))
			}
			if count < 1 {
				return exitErr(exitGeneric, errors.New("--count must be >= 1"))
			}

			prov, err := platform.Detect(cmd.Context())
			if err != nil {
				return errNetwork(err)
			}
			if prov.ICMP == nil {
				return errNetwork(errors.New("ICMP probe unavailable on this platform"))
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), pingTimeoutBase+time.Duration(count)*time.Second)
			defer cancel()

			stats, err := prov.ICMP.Ping(ctx, host, count)
			if err != nil {
				return errNetwork(err)
			}

			payload := pingPayload{
				Target:      stats.Target,
				Sent:        stats.Sent,
				Received:    stats.Received,
				LossPercent: stats.LossPercent,
				RTTMinMS:    millis(stats.RTTMin),
				RTTMeanMS:   millis(stats.RTTMean),
				RTTMaxMS:    millis(stats.RTTMax),
				JitterMS:    millis(stats.Jitter),
				Method:      stats.Method,
			}
			header := []string{"TARGET", "SENT", "RECV", "LOSS%", "MIN(ms)", "MEAN(ms)", "MAX(ms)", "JITTER(ms)", "METHOD"}
			rows := [][]string{{
				payload.Target,
				fmt.Sprint(payload.Sent),
				fmt.Sprint(payload.Received),
				fmt.Sprintf("%.1f", payload.LossPercent),
				fmt.Sprintf("%.2f", payload.RTTMinMS),
				fmt.Sprintf("%.2f", payload.RTTMeanMS),
				fmt.Sprintf("%.2f", payload.RTTMaxMS),
				fmt.Sprintf("%.2f", payload.JitterMS),
				payload.Method,
			}}
			return render(cmd, format, header, rows, payload)
		},
	}
	cmd.Flags().IntVar(&count, "count", defaultPingCount, "number of echo requests to send (>= 1)")
	return cmd
}
