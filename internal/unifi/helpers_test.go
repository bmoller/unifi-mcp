package unifi

import (
	"errors"
	"net/http"
	"testing"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/transport"
)

func asError(err error, target **Error) bool {
	return errors.As(err, target)
}

func newHTTPClient(s *fakeunifi.Server, key string) (*http.Client, error) {
	return transport.New([]transport.Pin{s.Pin()}, key)
}

// category returns the category of err, or fails the test when err is not an *Error.
func category(t *testing.T, err error) Category {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v is not *Error", err)
	}
	return e.Category
}
