package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	apiKeyHeader          = "X-API-KEY"
	dialTimeout           = 5 * time.Second
	handshakeTimeout      = 5 * time.Second
	responseHeaderTimeout = 10 * time.Second
	maxRetryAfter         = 2 * time.Second
)

// ErrNoPins reports an attempt to build a client without a pin.
var ErrNoPins = errors.New("at least one public-key pin is required")

// ErrMethodNotAllowed reports a request with a method other than GET.
var ErrMethodNotAllowed = errors.New("only GET requests are allowed")

// PinMismatchError reports a controller certificate whose public key matches no configured pin.
type PinMismatchError struct {
	Expected  []Pin
	Presented Pin
}

func (e *PinMismatchError) Error() string {
	exp := make([]string, len(e.Expected))
	for i, p := range e.Expected {
		exp[i] = p.String()
	}
	return fmt.Sprintf("certificate public key %s does not match the configured pin(s) %s",
		e.Presented, strings.Join(exp, ", "))
}

// BaseURL returns the HTTPS URL of the controller host.
func BaseURL(host string) string {
	if _, _, err := net.SplitHostPort(host); err != nil {
		if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
			return "https://[" + host + "]"
		}
	}
	return "https://" + host
}

// New returns an HTTP client that accepts only controllers whose certificate public key matches
// one of pins, sends apiKey in the X-API-KEY header, refuses every method except GET, and retries
// a failed GET at most twice.
func New(pins []Pin, apiKey string) (*http.Client, error) {
	if len(pins) == 0 {
		return nil, ErrNoPins
	}
	base := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: dialTimeout}).DialContext,
		TLSClientConfig:       pinnedTLSConfig(pins),
		TLSHandshakeTimeout:   handshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          4,
		IdleConnTimeout:       90 * time.Second,
	}
	rt := &readOnlyTransport{
		next:    base,
		apiKey:  apiKey,
		backoff: []time.Duration{250 * time.Millisecond, 500 * time.Millisecond},
	}
	return &http.Client{
		Transport: rt,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func pinnedTLSConfig(pins []Pin) *tls.Config {
	expected := append([]Pin(nil), pins...)
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		// The pin check in VerifyConnection replaces chain and host name verification: the
		// console's default certificate is self-signed, and the spec requires the pin also for
		// CA-issued certificates. VerifyConnection runs even when InsecureSkipVerify is set.
		InsecureSkipVerify: true, //nolint:gosec // see comment above
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("controller presented no certificate")
			}
			presented := SPKIPin(cs.PeerCertificates[0])
			if !containsPin(expected, presented) {
				return &PinMismatchError{Expected: expected, Presented: presented}
			}
			return nil
		},
	}
}

type readOnlyTransport struct {
	next    http.RoundTripper
	apiKey  string
	backoff []time.Duration
}

func (t *readOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, ErrMethodNotAllowed
	}
	r := req.Clone(req.Context())
	if t.apiKey != "" {
		r.Header.Set(apiKeyHeader, t.apiKey)
	}

	retryAfterUsed := false
	for attempt := 0; ; attempt++ {
		resp, err := t.next.RoundTrip(r)
		var wait time.Duration
		switch {
		case err != nil:
			if attempt >= len(t.backoff) || !retryableError(req.Context(), err) {
				return nil, err
			}
			wait = t.backoff[attempt]
		case resp.StatusCode == http.StatusBadGateway,
			resp.StatusCode == http.StatusServiceUnavailable,
			resp.StatusCode == http.StatusGatewayTimeout:
			if attempt >= len(t.backoff) {
				return resp, nil
			}
			wait = t.backoff[attempt]
		case resp.StatusCode == http.StatusTooManyRequests:
			d, ok := retryAfter(resp.Header.Get("Retry-After"))
			if retryAfterUsed || !ok || d > maxRetryAfter {
				return resp, nil
			}
			retryAfterUsed = true
			wait = d
		default:
			return resp, nil
		}
		if resp != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
			_ = resp.Body.Close()
		}
		if err := sleep(req.Context(), wait); err != nil {
			return nil, err
		}
	}
}

func retryableError(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	var pinErr *PinMismatchError
	if errors.As(err, &pinErr) {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF)
}

func retryAfter(v string) (time.Duration, bool) {
	secs, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || secs < 0 {
		return 0, false
	}
	return time.Duration(secs) * time.Second, true
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
