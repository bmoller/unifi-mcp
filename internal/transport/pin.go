package transport

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"strings"
)

const pinPrefix = "sha256//"

// Pin is the SHA-256 digest of a certificate's DER-encoded SubjectPublicKeyInfo.
type Pin [sha256.Size]byte

// ErrInvalidPin reports a pin that is not in the form sha256//<base64 of 32 bytes>.
var ErrInvalidPin = errors.New("pin must be sha256// followed by the base64 SHA-256 digest of the public key")

// ParsePin parses a pin in the format that curl --pinnedpubkey uses.
func ParsePin(s string) (Pin, error) {
	var p Pin
	enc, ok := strings.CutPrefix(s, pinPrefix)
	if !ok {
		return p, ErrInvalidPin
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(enc)
	if err != nil || len(raw) != len(p) {
		return p, ErrInvalidPin
	}
	copy(p[:], raw)
	return p, nil
}

// String returns the pin in sha256//<base64> form.
func (p Pin) String() string {
	return pinPrefix + base64.StdEncoding.EncodeToString(p[:])
}

// SPKIPin returns the pin of the certificate's public key.
func SPKIPin(cert *x509.Certificate) Pin {
	return sha256.Sum256(cert.RawSubjectPublicKeyInfo)
}

func containsPin(pins []Pin, p Pin) bool {
	for _, c := range pins {
		if subtle.ConstantTimeCompare(c[:], p[:]) == 1 {
			return true
		}
	}
	return false
}
