package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"strings"
)

var errCaptured = errors.New("certificate captured")

// CaptureCertificate opens a TLS connection to host, records the leaf certificate, and stops the
// handshake. It sends no HTTP request, so no credential leaves the process.
func CaptureCertificate(ctx context.Context, host string) (*x509.Certificate, error) {
	var leaf *x509.Certificate
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		// The certificate is not trusted here; the operator compares its fingerprint before it
		// becomes a pin.
		InsecureSkipVerify: true, //nolint:gosec // see comment above
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) > 0 {
				leaf = cs.PeerCertificates[0]
			}
			return errCaptured
		},
	}
	if h, _, err := net.SplitHostPort(hostPort(host)); err == nil && net.ParseIP(h) == nil {
		cfg.ServerName = h
	}
	d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: dialTimeout}, Config: cfg}
	conn, err := d.DialContext(ctx, "tcp", hostPort(host))
	if conn != nil {
		_ = conn.Close()
	}
	if leaf != nil {
		return leaf, nil
	}
	if err == nil {
		err = errors.New("controller presented no certificate")
	}
	return nil, err
}

func hostPort(host string) string {
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), "443")
}
