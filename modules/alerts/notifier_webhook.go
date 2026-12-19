// modules/alerts/notifier_webhook.go
// Notifier that POSTs each alert as JSON to a URL.
// Used by modules/cmd/sentineld; depends on modules/domain and net/http.

package alerts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
)

const (
	defaultWebhookTimeout = 5 * time.Second
	maxDrain              = 4 << 10 // bytes of the response body read before closing it
)

// WebhookNotifier POSTs the same JSON as StdoutNotifier to a URL. It does not
// retry. Errors never include the URL, because webhook URLs often hold a secret.
type WebhookNotifier struct {
	url     string
	timeout time.Duration
	client  *http.Client
	clock   func() time.Time
}

// NewWebhookNotifier returns a notifier for url. A timeout that is not positive
// means 5 seconds.
func NewWebhookNotifier(url string, timeout time.Duration) *WebhookNotifier {
	if timeout <= 0 {
		timeout = defaultWebhookTimeout
	}
	return &WebhookNotifier{url: url, timeout: timeout, client: &http.Client{}, clock: time.Now}
}

// Notify sends ev. The request ends at the earlier of ctx's deadline and the
// notifier's timeout. A status outside 2xx is an error that names the status.
func (n *WebhookNotifier) Notify(ctx context.Context, ev domain.Event) error {
	body, err := encodeEvent(n.clock(), ev)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, n.timeout) // keeps the earlier deadline
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("alerts: webhook: build request: %w", stripURL(err))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "dsrnet-sentinel")

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("alerts: webhook: send: %w", stripURL(err))
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrain))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("alerts: webhook: unexpected response status %s", resp.Status)
	}
	return nil
}

// stripURL removes the URL that net/http puts in its errors.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
