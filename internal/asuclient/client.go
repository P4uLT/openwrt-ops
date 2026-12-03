// Package asuclient owns every network request the CLI makes to the
// public ASU build service. It is the only component that talks to the
// service: request preparation and image verification stay offline. The
// transport is bounded and conservative: one fixed HTTPS origin, HTTP/1.1
// with fresh connections, no redirects, no transparent content decoding,
// and hard limits on every response body.
package asuclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Origin is the only public ASU origin this client contacts. There is no
// endpoint flag or environment override: redirecting the CLI elsewhere is
// never supported.
const Origin = "https://sysupgrade.openwrt.org"

// MetadataLimit bounds any single metadata response body (8 MiB). Larger
// bodies are rejected without buffering them.
const MetadataLimit int64 = 8 << 20

// MetadataTimeout and TransferTimeout are the per-request context budgets.
const (
	MetadataTimeout = 30 * time.Second
	TransferTimeout = 20 * time.Minute
)

// ErrStatus marks a failed status lookup: transport failure, an
// unusable response, or an unknown state combination. A lookup that
// succeeded returns a BuildStatus instead, whatever its state.
var ErrStatus = errors.New("ASU status lookup failed")

// Client performs bounded requests against the public ASU service.
type Client struct {
	origin   string
	http     *http.Client
	metadata time.Duration
	transfer time.Duration
}

// New returns the production client against the fixed public origin.
func New() *Client {
	return &Client{
		origin:   Origin,
		http:     &http.Client{Transport: newTransport(), CheckRedirect: refuseRedirect},
		metadata: MetadataTimeout,
		transfer: TransferTimeout,
	}
}

// newTransport builds a conservative transport: HTTP/1.1 only, a fresh
// connection per request (nothing is reused or replayed), and no
// transparent gzip decoding — response bodies are read as delivered.
// Proxy configuration from the environment is deliberately ignored; the
// public origin is the only destination.
func newTransport() *http.Transport {
	return &http.Transport{
		Proxy:              nil,
		DisableKeepAlives:  true,
		DisableCompression: true,
		ForceAttemptHTTP2:  false,
		TLSNextProto:       map[string]func(string, *tls.Conn) http.RoundTripper{},
	}
}

// refuseRedirect stops the standard client from following redirects. The
// 3xx response is returned to the caller, which rejects it; no second
// request is ever issued to a redirect destination.
func refuseRedirect(req *http.Request, via []*http.Request) error {
	return http.ErrUseLastResponse
}

// failure wraps a bounded, service-safe message: transport errors are
// included as-is, but response content never reaches this format.
func failure(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrStatus, fmt.Sprintf(format, args...))
}

// get performs exactly one GET against the fixed origin under the given
// context budget. The response body is the caller's to close.
func (c *Client) get(ctx context.Context, path string, budget time.Duration) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	return c.doGet(ctx, path)
}

// doGet performs one GET under a context the caller already budgeted.
// Fetch uses it so the transfer deadline stays active through
// verification instead of ending with the response.
func (c *Client) doGet(ctx context.Context, path string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+path, nil)
	if err != nil {
		return nil, failure("cannot build the request")
	}
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		// Keep the cause chain intact so context cancellation and
		// deadlines stay recognizable to callers.
		return nil, fmt.Errorf("%w: %w", ErrStatus, err)
	}
	return response, nil
}

// post performs exactly one POST of the given bytes against the fixed
// origin under the metadata budget. Redirects are refused like every
// other request; the caller classifies the response.
func (c *Client) post(ctx context.Context, path string, body []byte) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, c.metadata)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSubmit, err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSubmit, err)
	}
	return response, nil
}

// limitedBody reads at most limit bytes plus one and reports whether the
// response was larger. The plus-one byte proves oversize without
// buffering an unbounded body.
func limitedBody(response *http.Response, limit int64) ([]byte, bool, error) {
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, false, failure("cannot read the response")
	}
	return body, int64(len(body)) > limit, nil
}
