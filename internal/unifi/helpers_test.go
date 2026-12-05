package unifi

import (
	"errors"
	"net/http"

	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
	"github.com/bmoller/unifi-mcp/internal/transport"
)

func asError(err error, target **Error) bool {
	return errors.As(err, target)
}

func newHTTPClient(s *fakeunifi.Server, key string) (*http.Client, error) {
	return transport.New([]transport.Pin{s.Pin()}, key)
}
