// modules/diagnostics/speed.go
// HTTP speed test measuring latency, jitter, download and upload throughput.
// Used by the GUI diagnostics page; depends on the standard library only.

package diagnostics

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	defaultSpeedBaseURL  = "https://speed.cloudflare.com"
	defaultSpeedDuration = 5 * time.Second
	defaultSpeedSamples  = 5
	defaultSpeedMaxBytes = 25 << 20
	speedLatencyTimeout  = 5 * time.Second
)

// SpeedResult summarizes one speed test.
type SpeedResult struct {
	DownloadMbps  float64
	UploadMbps    float64
	Latency       time.Duration
	Jitter        time.Duration
	DownloadBytes int64
	UploadBytes   int64
	Duration      time.Duration
}

// SpeedTester runs HTTP-based latency, download and upload measurements.
type SpeedTester struct {
	Client   *http.Client
	BaseURL  string
	Duration time.Duration
	Samples  int
	MaxBytes int64
}

// NewSpeedTester returns a tester using the Cloudflare speed endpoints.
func NewSpeedTester() *SpeedTester {
	return &SpeedTester{
		Client:   &http.Client{},
		BaseURL:  defaultSpeedBaseURL,
		Duration: defaultSpeedDuration,
		Samples:  defaultSpeedSamples,
		MaxBytes: defaultSpeedMaxBytes,
	}
}

// Run measures latency/jitter, download and upload in sequence.
func (s *SpeedTester) Run(ctx context.Context) (SpeedResult, error) {
	if s == nil {
		return SpeedResult{}, fmt.Errorf("speed: no tester")
	}
	base := strings.TrimRight(s.BaseURL, "/")
	if base == "" {
		base = defaultSpeedBaseURL
	}
	client := s.Client
	if client == nil {
		client = &http.Client{}
	}
	duration := s.Duration
	if duration <= 0 {
		duration = defaultSpeedDuration
	}
	samples := s.Samples
	if samples <= 0 {
		samples = defaultSpeedSamples
	}
	maxBytes := s.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultSpeedMaxBytes
	}
	start := time.Now()
	var res SpeedResult

	latencies := make([]time.Duration, 0, samples)
	latencyURL := base + "/__down?bytes=0"
	for i := 0; i < samples; i++ {
		if err := ctx.Err(); err != nil {
			return res, fmt.Errorf("speed: %w", err)
		}
		d, err := measureLatency(ctx, client, latencyURL)
		if err != nil {
			return res, fmt.Errorf("speed latency: %w", err)
		}
		latencies = append(latencies, d)
	}
	res.Latency = meanDuration(latencies)
	res.Jitter = jitterDuration(latencies)

	dlBytes, dlElapsed, err := measureDownload(ctx, client, base+"/__down?bytes="+strconv.FormatInt(maxBytes, 10),
		maxBytes, duration)
	if err != nil {
		return res, fmt.Errorf("speed download: %w", err)
	}
	res.DownloadBytes = dlBytes
	res.DownloadMbps = mbps(dlBytes, dlElapsed)

	ulBytes, ulElapsed, err := measureUpload(ctx, client, base+"/__up", maxBytes, duration)
	if err != nil {
		return res, fmt.Errorf("speed upload: %w", err)
	}
	res.UploadBytes = ulBytes
	res.UploadMbps = mbps(ulBytes, ulElapsed)
	res.Duration = time.Since(start)
	return res, nil
}

func measureLatency(ctx context.Context, client *http.Client, url string) (time.Duration, error) {
	runCtx, cancel := context.WithTimeout(ctx, speedLatencyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(runCtx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return 0, fmt.Errorf("latency status %s", resp.Status)
	}
	return elapsed, nil
}

func measureDownload(ctx context.Context, client *http.Client, url string, maxBytes int64,
	duration time.Duration) (int64, time.Duration, error) {
	runCtx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()
	req, err := http.NewRequestWithContext(runCtx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, time.Since(start), fmt.Errorf("%w", ctxErr)
		}
		if runCtx.Err() != nil {
			return 0, time.Since(start), fmt.Errorf("timed out")
		}
		return 0, time.Since(start), err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return 0, 0, fmt.Errorf("download status %s", resp.Status)
	}
	n, copyErr := io.Copy(io.Discard, io.LimitReader(resp.Body, maxBytes))
	elapsed := time.Since(start)
	if copyErr != nil && runCtx.Err() == nil && ctx.Err() == nil {
		return n, elapsed, copyErr
	}
	if n == 0 {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, elapsed, ctxErr
		}
		return 0, elapsed, fmt.Errorf("no data downloaded")
	}
	return n, elapsed, nil
}

func measureUpload(ctx context.Context, client *http.Client, url string, maxBytes int64,
	duration time.Duration) (int64, time.Duration, error) {
	runCtx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()
	body := &countingReader{r: io.LimitReader(zeroReader{}, maxBytes)}
	req, err := http.NewRequestWithContext(runCtx, http.MethodPost, url, io.NopCloser(body))
	if err != nil {
		return 0, 0, err
	}
	req.ContentLength = maxBytes
	req.Header.Set("Content-Type", "application/octet-stream")
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return body.n, elapsed, ctxErr
		}
		if runCtx.Err() != nil && body.n > 0 {
			return body.n, elapsed, nil
		}
		if runCtx.Err() != nil {
			return 0, elapsed, fmt.Errorf("timed out")
		}
		return body.n, elapsed, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return body.n, elapsed, fmt.Errorf("upload status %s", resp.Status)
	}
	if body.n == 0 {
		return 0, elapsed, fmt.Errorf("no data uploaded")
	}
	return body.n, elapsed, nil
}

func mbps(bytes int64, elapsed time.Duration) float64 {
	if elapsed <= 0 || bytes <= 0 {
		return 0
	}
	return float64(bytes) * 8 / elapsed.Seconds() / 1e6
}

func meanDuration(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	var total time.Duration
	for _, v := range values {
		total += v
	}
	return total / time.Duration(len(values))
}

func jitterDuration(values []time.Duration) time.Duration {
	if len(values) < 2 {
		return 0
	}
	var total time.Duration
	for i := 1; i < len(values); i++ {
		diff := values[i] - values[i-1]
		if diff < 0 {
			diff = -diff
		}
		total += diff
	}
	return total / time.Duration(len(values)-1)
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
