package transport

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testKey = "test-api-key-4d2e"

func serverPin(t *testing.T, s *httptest.Server) Pin {
	t.Helper()
	return SPKIPin(s.Certificate())
}

func host(s *httptest.Server) string {
	return strings.TrimPrefix(s.URL, "https://")
}

func fastClient(t *testing.T, pins []Pin) *http.Client {
	t.Helper()
	c, err := New(pins, testKey)
	if err != nil {
		t.Fatal(err)
	}
	c.Transport.(*readOnlyTransport).backoff = []time.Duration{time.Millisecond, time.Millisecond}
	return c
}

func get(t *testing.T, c *http.Client, url string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(req)
	if resp != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	return resp, err
}

func TestNewRequiresPin(t *testing.T) {
	if _, err := New(nil, testKey); !errors.Is(err, ErrNoPins) {
		t.Fatalf("New(nil) error = %v, want ErrNoPins", err)
	}
}

func TestPinMatchSendsAPIKey(t *testing.T) {
	var gotKey string
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-API-KEY")
		_, _ = io.WriteString(w, "ok")
	}))
	defer s.Close()
	c := fastClient(t, []Pin{serverPin(t, s)})
	resp, err := get(t, c, BaseURL(host(s))+"/x")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || gotKey != testKey {
		t.Fatalf("status %d key %q", resp.StatusCode, gotKey)
	}
}

func TestEmptyKeySendsNoHeader(t *testing.T) {
	present := true
	s := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, present = r.Header["X-Api-Key"]
	}))
	defer s.Close()
	c, err := New([]Pin{serverPin(t, s)}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := get(t, c, s.URL); err != nil {
		t.Fatal(err)
	}
	if present {
		t.Fatal("X-API-KEY header sent with an empty key")
	}
}

func TestSecondPinAccepted(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer s.Close()
	other := SPKIPin(newCert(t))
	c := fastClient(t, []Pin{other, serverPin(t, s)})
	if _, err := get(t, c, s.URL); err != nil {
		t.Fatalf("second pin refused: %v", err)
	}
}

func TestPinMismatchRefused(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer s.Close()
	wrong := SPKIPin(newCert(t))
	c := fastClient(t, []Pin{wrong})
	_, err := get(t, c, s.URL)
	var pe *PinMismatchError
	if !errors.As(err, &pe) {
		t.Fatalf("error = %v, want PinMismatchError", err)
	}
	if pe.Presented != serverPin(t, s) || len(pe.Expected) != 1 || pe.Expected[0] != wrong {
		t.Fatalf("mismatch details wrong: %+v", pe)
	}
	msg := pe.Error()
	if !strings.Contains(msg, wrong.String()) || !strings.Contains(msg, serverPin(t, s).String()) {
		t.Fatalf("message lacks fingerprints: %s", msg)
	}
	if strings.Contains(msg, testKey) {
		t.Fatal("message contains the API key")
	}
	if hits.Load() != 0 {
		t.Fatal("request reached the server after a pin mismatch")
	}
}

// A certificate signed by a trusted CA is still refused when its public key is not pinned.
func TestPinMismatchRefusedForCASignedCertificate(t *testing.T) {
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, _ := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	ca, _ := x509.ParseCertificate(caDER)
	leafKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, _ := x509.CreateCertificate(rand.Reader, leafTmpl, ca, &leafKey.PublicKey, caKey)
	leaf, _ := x509.ParseCertificate(leafDER)

	s := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	s.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leafDER, caDER}, PrivateKey: leafKey, Leaf: leaf}}}
	s.StartTLS()
	defer s.Close()

	pool := x509.NewCertPool()
	pool.AddCert(ca)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool}); err != nil {
		t.Fatalf("test certificate does not chain to the test CA: %v", err)
	}

	c := fastClient(t, []Pin{SPKIPin(ca)})
	var pe *PinMismatchError
	if _, err := get(t, c, s.URL); !errors.As(err, &pe) {
		t.Fatalf("CA-signed certificate with unpinned key: error = %v, want PinMismatchError", err)
	}
	c = fastClient(t, []Pin{SPKIPin(leaf)})
	if _, err := get(t, c, s.URL); err != nil {
		t.Fatalf("pinned CA-signed certificate refused: %v", err)
	}
}

func TestNonGetMethodsRefusedBeforeNetwork(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer s.Close()
	c := fastClient(t, []Pin{serverPin(t, s)})
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions} {
		req, _ := http.NewRequestWithContext(context.Background(), m, s.URL, strings.NewReader("{}"))
		resp, err := c.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		if !errors.Is(err, ErrMethodNotAllowed) {
			t.Errorf("%s: error = %v, want ErrMethodNotAllowed", m, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests reached the server", hits.Load())
	}
}

func TestRetriesBoundedForServerErrors(t *testing.T) {
	for _, code := range []int{http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
		var hits atomic.Int32
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			w.WriteHeader(code)
		}))
		c := fastClient(t, []Pin{serverPin(t, s)})
		resp, err := get(t, c, s.URL)
		if err != nil || resp.StatusCode != code {
			t.Fatalf("%d: resp %v err %v", code, resp, err)
		}
		if hits.Load() != 3 {
			t.Errorf("%d: %d attempts, want 3", code, hits.Load())
		}
		s.Close()
	}
}

func TestRetrySucceedsAfterTransientError(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer s.Close()
	resp, err := get(t, fastClient(t, []Pin{serverPin(t, s)}), s.URL)
	if err != nil || resp.StatusCode != http.StatusOK || hits.Load() != 2 {
		t.Fatalf("resp %v err %v hits %d", resp, err, hits.Load())
	}
}

func TestNoRetryForClientErrors(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer s.Close()
	if _, err := get(t, fastClient(t, []Pin{serverPin(t, s)}), s.URL); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("%d attempts, want 1", hits.Load())
	}
}

func TestTooManyRequests(t *testing.T) {
	cases := []struct {
		name       string
		retryAfter string
		wantHits   int32
	}{
		{"short retry-after retried once", "0", 2},
		{"long retry-after not retried", "30", 1},
		{"missing retry-after not retried", "", 1},
		{"bad retry-after not retried", "soon", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			defer s.Close()
			resp, err := get(t, fastClient(t, []Pin{serverPin(t, s)}), s.URL)
			if err != nil || resp.StatusCode != http.StatusTooManyRequests {
				t.Fatalf("resp %v err %v", resp, err)
			}
			if hits.Load() != tc.wantHits {
				t.Fatalf("%d attempts, want %d", hits.Load(), tc.wantHits)
			}
		})
	}
}

func TestConnectionErrorRetriedThenFails(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var accepts atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = conn.Close()
		}
	}()
	defer func() { _ = ln.Close() }()
	c := fastClient(t, []Pin{SPKIPin(newCert(t))})
	if _, err := get(t, c, BaseURL(ln.Addr().String())); err == nil {
		t.Fatal("expected an error")
	}
	if accepts.Load() != 3 {
		t.Fatalf("%d connection attempts, want 3", accepts.Load())
	}
}

func TestContextCancelStopsRetries(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer s.Close()
	c, _ := New([]Pin{serverPin(t, s)}, testKey)
	c.Transport.(*readOnlyTransport).backoff = []time.Duration{time.Hour, time.Hour}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	resp, err := c.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.invalid/", http.StatusFound)
	}))
	defer s.Close()
	resp, err := get(t, fastClient(t, []Pin{serverPin(t, s)}), s.URL)
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("resp %v err %v", resp, err)
	}
}

func TestBaseURL(t *testing.T) {
	cases := map[string]string{
		"192.168.1.1":       "https://192.168.1.1",
		"unifi.lan:8443":    "https://unifi.lan:8443",
		"fe80::1":           "https://[fe80::1]",
		"[fe80::1]:443":     "https://[fe80::1]:443",
		"console.home.arpa": "https://console.home.arpa",
	}
	for in, want := range cases {
		if got := BaseURL(in); got != want {
			t.Errorf("BaseURL(%q) = %q, want %q", in, got, want)
		}
	}
}
