package unifi

import (
	"encoding/json"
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

// wantInvalid serves body at path and requires that call fails with CategoryControllerError.
func wantInvalid(t *testing.T, path, body string, call func(*Client) error) {
	t.Helper()
	c, s := newTestClient(t)
	s.JSON(path, http.StatusOK, []byte(body))
	if got := category(t, call(c)); got != CategoryControllerError {
		t.Fatalf("category %s for %s", got, body)
	}
}

// wantInvalidItem serves item as the only element of the list at path and requires that call
// fails with CategoryControllerError.
func wantInvalidItem(t *testing.T, path, item string, call func(*Client) error) {
	t.Helper()
	c, s := newTestClient(t)
	s.ListItems(path, []json.RawMessage{json.RawMessage(item)})
	if got := category(t, call(c)); got != CategoryControllerError {
		t.Fatalf("category %s for %s", got, item)
	}
}

func newConfigurationClient(t *testing.T) *Client {
	t.Helper()
	c, s := newTestClient(t)
	s.InstallConfiguration()
	return c
}

var page = ListOptions{Limit: 50}
