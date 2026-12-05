package transport

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestParsePinRoundTrip(t *testing.T) {
	raw := sha256.Sum256([]byte("example"))
	text := "sha256//" + base64.StdEncoding.EncodeToString(raw[:])
	p, err := ParsePin(text)
	if err != nil {
		t.Fatalf("ParsePin: %v", err)
	}
	if p.String() != text {
		t.Fatalf("String() = %q, want %q", p.String(), text)
	}
}

func TestParsePinRejectsInvalid(t *testing.T) {
	raw := sha256.Sum256([]byte("example"))
	good := base64.StdEncoding.EncodeToString(raw[:])
	cases := map[string]string{
		"empty":          "",
		"no prefix":      good,
		"wrong prefix":   "sha1//" + good,
		"bad base64":     "sha256//" + strings.Repeat("!", 44),
		"short":          "sha256//" + base64.StdEncoding.EncodeToString(raw[:16]),
		"long":           "sha256//" + base64.StdEncoding.EncodeToString(append(raw[:], 0)),
		"url alphabet":   "sha256//" + base64.URLEncoding.EncodeToString(raw[:]) + "x",
		"no padding":     "sha256//" + strings.TrimRight(good, "="),
		"trailing space": "sha256//" + good + " ",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParsePin(in); err == nil {
				t.Fatalf("ParsePin(%q) succeeded, want error", in)
			}
		})
	}
}

func TestSPKIPinMatchesOpenSSLPipeline(t *testing.T) {
	cert := newCert(t)
	// Equivalent to: openssl x509 -pubkey | openssl pkey -pubin -outform der | openssl dgst -sha256 -binary | base64
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	want := "sha256//" + base64.StdEncoding.EncodeToString(sum[:])
	if got := SPKIPin(cert).String(); got != want {
		t.Fatalf("SPKIPin = %q, want %q", got, want)
	}
}

func TestPinsContains(t *testing.T) {
	a := SPKIPin(newCert(t))
	b := SPKIPin(newCert(t))
	if !containsPin([]Pin{b, a}, a) {
		t.Fatal("containsPin did not find a configured pin")
	}
	if containsPin([]Pin{b}, a) {
		t.Fatal("containsPin found a pin that is not configured")
	}
}

func newCert(t *testing.T) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}
