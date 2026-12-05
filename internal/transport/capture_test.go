package transport

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestCaptureCertificateSendsNoRequest(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer s.Close()
	cert, err := CaptureCertificate(context.Background(), host(s))
	if err != nil {
		t.Fatal(err)
	}
	if SPKIPin(cert) != serverPin(t, s) {
		t.Fatal("captured certificate is not the server certificate")
	}
	if hits.Load() != 0 {
		t.Fatal("capture sent an HTTP request")
	}
}

func TestCaptureCertificateConnectionError(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	_ = ln.Close()
	if _, err := CaptureCertificate(context.Background(), addr); err == nil {
		t.Fatal("expected an error for a closed port")
	}
}

func TestHostPort(t *testing.T) {
	cases := map[string]string{
		"192.168.1.1":    "192.168.1.1:443",
		"unifi.lan:8443": "unifi.lan:8443",
		"fe80::1":        "[fe80::1]:443",
		"[fe80::1]":      "[fe80::1]:443",
		"[fe80::1]:8443": "[fe80::1]:8443",
	}
	for in, want := range cases {
		if got := hostPort(in); got != want {
			t.Errorf("hostPort(%q) = %q, want %q", in, got, want)
		}
	}
}
