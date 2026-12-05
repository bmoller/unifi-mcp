package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/secret"
	"github.com/bmoller/unifi-mcp/internal/transport"
)

type fakeStore struct {
	mu      sync.Mutex
	keys    map[string]string
	getErr  error
	setErr  error
	sets    int
	closed  bool
	openErr error
}

func (f *fakeStore) Get(_ context.Context, host string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return "", f.getErr
	}
	k, ok := f.keys[host]
	if !ok {
		return "", secret.ErrNotFound
	}
	return k, nil
}

func (f *fakeStore) Set(_ context.Context, host, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setErr != nil {
		return f.setErr
	}
	if f.keys == nil {
		f.keys = map[string]string{}
	}
	f.keys[host] = key
	f.sets++
	return nil
}

func (f *fakeStore) Close() error {
	f.closed = true
	return nil
}

type fakeTerminal struct {
	tty       bool
	passwords []string
}

func (f *fakeTerminal) IsTerminal() bool { return f.tty }

func (f *fakeTerminal) ReadPassword() (string, error) {
	if len(f.passwords) == 0 {
		return "", errors.New("no password")
	}
	p := f.passwords[0]
	f.passwords = f.passwords[1:]
	return p, nil
}

type testApp struct {
	*app
	out, errOut *bytes.Buffer
	store       *fakeStore
	term        *fakeTerminal
	serverSide  mcp.Transport
	clientSide  mcp.Transport
}

func newTestApp(input string) *testApp {
	st, ct := mcp.NewInMemoryTransports()
	ta := &testApp{
		out: &bytes.Buffer{}, errOut: &bytes.Buffer{},
		store:      &fakeStore{keys: map[string]string{}},
		term:       &fakeTerminal{tty: true},
		serverSide: st, clientSide: ct,
	}
	ta.app = &app{
		stdin:  strings.NewReader(input),
		stdout: ta.out,
		stderr: ta.errOut,
		openStore: func() (store, error) {
			if ta.store.openErr != nil {
				return nil, ta.store.openErr
			}
			return ta.store, nil
		},
		terminal:   ta.term,
		transport:  func() mcp.Transport { return ta.serverSide },
		capture:    transport.CaptureCertificate,
		executable: func() (string, error) { return "/usr/local/bin/unifi-mcp", nil },
	}
	return ta
}
