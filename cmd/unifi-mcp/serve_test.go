package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/config"
	"github.com/bmoller/unifi-mcp/internal/secret"
	"github.com/bmoller/unifi-mcp/internal/testutil/fakeunifi"
)

func writeConfig(t *testing.T, fake *fakeunifi.Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Config{Version: 1, Host: fake.Host(), SiteID: fakeunifi.SiteID, SiteName: "Default", Pins: []string{fake.Pin().String()}}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestServeStartupFailures(t *testing.T) {
	fake := fakeunifi.New(t)
	good := writeConfig(t, fake)
	loose := writeConfig(t, fake)
	if err := os.Chmod(loose, 0o644); err != nil {
		t.Fatal(err)
	}
	invalid := filepath.Join(t.TempDir(), "invalid.json")
	if err := os.WriteFile(invalid, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		path    string
		openErr error
		getErr  error
		want    []string
		notWant string
	}{
		{"missing file", filepath.Join(t.TempDir(), "none.json"), nil, nil, []string{"not found", "unifi-mcp setup"}, ""},
		{"invalid file", invalid, nil, nil, []string{"invalid configuration", "unifi-mcp setup"}, ""},
		{"loose permissions", loose, nil, nil, []string{"0600", "chmod 600"}, "setup"},
		{"no provider", good, secret.ErrNoProvider, nil, []string{"Secret Service"}, ""},
		{"locked", good, nil, secret.ErrLocked, []string{"locked"}, ""},
		{"no key", good, nil, secret.ErrNotFound, []string{"setup"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ta := newTestApp("")
			ta.store.openErr = tc.openErr
			ta.store.getErr = tc.getErr
			if code := ta.run([]string{"-c", tc.path, "serve"}); code != exitFailure {
				t.Fatalf("exit %d", code)
			}
			for _, w := range tc.want {
				if !strings.Contains(ta.errOut.String(), w) {
					t.Fatalf("stderr lacks %q: %s", w, ta.errOut)
				}
			}
			if tc.notWant != "" && strings.Contains(ta.errOut.String(), tc.notWant) {
				t.Fatalf("stderr contains %q: %s", tc.notWant, ta.errOut)
			}
			if ta.out.Len() != 0 {
				t.Fatalf("standard output used: %q", ta.out)
			}
		})
	}
}

func TestServeRunsSession(t *testing.T) {
	fake := fakeunifi.New(t)
	path := writeConfig(t, fake)
	ta := newTestApp("")
	ta.store.keys[fake.Host()] = fakeunifi.APIKey

	done := make(chan int, 1)
	go func() { done <- ta.run([]string{"--config", path, "serve", "-l", "debug"}) }()

	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cs, err := c.Connect(ctx, ta.clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	if init := cs.InitializeResult(); init == nil || init.ServerInfo.Name != "unifi-mcp" {
		t.Fatalf("server info %+v", init)
	}
	if _, err := cs.ListTools(ctx, nil); err != nil {
		t.Fatal(err)
	}
	_ = cs.Close()
	select {
	case code := <-done:
		if code != exitOK {
			t.Fatalf("exit %d: %s", code, ta.errOut)
		}
	case <-ctx.Done():
		t.Fatal("serve did not stop")
	}
	if ta.out.Len() != 0 {
		t.Fatalf("standard output used outside the protocol: %q", ta.out)
	}
	if !strings.Contains(ta.errOut.String(), "level=") {
		t.Fatal("no log output on standard error")
	}
	if strings.Contains(ta.errOut.String(), fakeunifi.APIKey) {
		t.Fatal("API key logged")
	}
	if !ta.store.closed {
		t.Fatal("store not closed")
	}
}
