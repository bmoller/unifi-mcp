package secret

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

const coll = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")

// fakeBus is an in-memory Secret Service with one default collection.
type fakeBus struct {
	alias      dbus.ObjectPath
	locked     any
	items      map[string]fakeItem // keyed by host
	calls      []string
	algorithms []string
	failWith   map[string]error // keyed by method
	prompt     dbus.ObjectPath
	sessions   int
}

type fakeItem struct {
	label string
	attrs map[string]string
	value []byte
	ctype string
}

func newFakeBus() *fakeBus {
	return &fakeBus{alias: coll, locked: false, items: map[string]fakeItem{}, failWith: map[string]error{}, prompt: "/"}
}

func (f *fakeBus) call(_ context.Context, path dbus.ObjectPath, method string, args []any, out ...any) error {
	f.calls = append(f.calls, method)
	if err := f.failWith[method]; err != nil {
		return err
	}
	switch method {
	case serviceIface + ".ReadAlias":
		*out[0].(*dbus.ObjectPath) = f.alias
	case serviceIface + ".OpenSession":
		f.algorithms = append(f.algorithms, args[0].(string))
		f.sessions++
		*out[1].(*dbus.ObjectPath) = "/org/freedesktop/secrets/session/1"
	case sessionIface + ".Close":
		f.sessions--
	case collectionIface + ".SearchItems":
		attrs := args[0].(map[string]string)
		var found []dbus.ObjectPath
		for host, it := range f.items {
			if reflect.DeepEqual(it.attrs, attrs) {
				found = append(found, dbus.ObjectPath("/item/"+host))
			}
		}
		*out[0].(*[]dbus.ObjectPath) = found
	case itemIface + ".GetSecret":
		host := strings.TrimPrefix(string(path), "/item/")
		it := f.items[host]
		*out[0].(*wireSecret) = wireSecret{Session: args[0].(dbus.ObjectPath), Value: it.value, ContentType: it.ctype}
	case collectionIface + ".CreateItem":
		props := args[0].(map[string]dbus.Variant)
		sec := args[1].(wireSecret)
		if replace, _ := args[2].(bool); !replace {
			return errors.New("replace must be true")
		}
		attrs := props[itemIface+".Attributes"].Value().(map[string]string)
		f.items[attrs["host"]] = fakeItem{
			label: props[itemIface+".Label"].Value().(string),
			attrs: attrs, value: sec.Value, ctype: sec.ContentType,
		}
		*out[0].(*dbus.ObjectPath) = dbus.ObjectPath("/item/" + attrs["host"])
		*out[1].(*dbus.ObjectPath) = f.prompt
	default:
		return errors.New("unexpected method " + method)
	}
	return nil
}

func (f *fakeBus) property(path dbus.ObjectPath, name string) (dbus.Variant, error) {
	f.calls = append(f.calls, name)
	if err := f.failWith[name]; err != nil {
		return dbus.Variant{}, err
	}
	if path != f.alias || name != collectionIface+".Locked" {
		return dbus.Variant{}, errors.New("unexpected property")
	}
	return dbus.MakeVariant(f.locked), nil
}

func TestSetThenGet(t *testing.T) {
	fb := newFakeBus()
	s := &Service{bus: fb}
	ctx := context.Background()
	if err := s.Set(ctx, "192.168.1.1", "key-1"); err != nil {
		t.Fatal(err)
	}
	it := fb.items["192.168.1.1"]
	if it.label != "UniFi MCP API key (192.168.1.1)" || it.ctype != "text/plain" {
		t.Fatalf("item = %+v", it)
	}
	if !reflect.DeepEqual(it.attrs, map[string]string{"application": "unifi-mcp", "host": "192.168.1.1"}) {
		t.Fatalf("attributes = %v", it.attrs)
	}
	got, err := s.Get(ctx, "192.168.1.1")
	if err != nil || got != "key-1" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if err := s.Set(ctx, "192.168.1.1", "key-2"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, "192.168.1.1"); got != "key-2" {
		t.Fatalf("replace failed: %q", got)
	}
	for _, a := range fb.algorithms {
		if a != "plain" {
			t.Fatalf("session algorithm %q, want plain", a)
		}
	}
	if fb.sessions != 0 {
		t.Fatalf("%d sessions left open", fb.sessions)
	}
	for _, c := range fb.calls {
		if strings.HasSuffix(c, ".Unlock") {
			t.Fatal("Unlock was called")
		}
	}
}

func TestGetNotFound(t *testing.T) {
	s := &Service{bus: newFakeBus()}
	if _, err := s.Get(context.Background(), "other"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestGetEmptySecret(t *testing.T) {
	fb := newFakeBus()
	fb.items["h"] = fakeItem{attrs: attributes("h")}
	if _, err := (&Service{bus: fb}).Get(context.Background(), "h"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestLockedCollection(t *testing.T) {
	for _, locked := range []any{true, "not a bool"} {
		fb := newFakeBus()
		fb.locked = locked
		s := &Service{bus: fb}
		if _, err := s.Get(context.Background(), "h"); !errors.Is(err, ErrLocked) {
			t.Fatalf("Get error = %v, want ErrLocked", err)
		}
		if err := s.Set(context.Background(), "h", "k"); !errors.Is(err, ErrLocked) {
			t.Fatalf("Set error = %v, want ErrLocked", err)
		}
	}
}

func TestCreateItemNeedsPrompt(t *testing.T) {
	fb := newFakeBus()
	fb.prompt = "/org/freedesktop/secrets/prompt/1"
	if err := (&Service{bus: fb}).Set(context.Background(), "h", "k"); !errors.Is(err, ErrLocked) {
		t.Fatalf("error = %v, want ErrLocked", err)
	}
}

func TestNoDefaultCollection(t *testing.T) {
	fb := newFakeBus()
	fb.alias = "/"
	if _, err := (&Service{bus: fb}).Get(context.Background(), "h"); !errors.Is(err, ErrNoProvider) {
		t.Fatalf("error = %v, want ErrNoProvider", err)
	}
}

func TestDBusErrorMapping(t *testing.T) {
	cases := []struct {
		name   string
		method string
		err    error
		want   error
	}{
		{"service unknown", serviceIface + ".ReadAlias", dbus.Error{Name: errServiceUnknown}, ErrNoProvider},
		{"no owner", serviceIface + ".ReadAlias", &dbus.Error{Name: errNameHasNoOwner}, ErrNoProvider},
		{"item locked", itemIface + ".GetSecret", dbus.Error{Name: errIsLocked}, ErrLocked},
		{"no such object", collectionIface + ".SearchItems", dbus.Error{Name: errNoSuchObject}, ErrNotFound},
		{"property failure", collectionIface + ".Locked", dbus.Error{Name: errServiceUnknown}, ErrNoProvider},
		{"session failure", serviceIface + ".OpenSession", dbus.Error{Name: errServiceUnknown}, ErrNoProvider},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fb := newFakeBus()
			fb.items["h"] = fakeItem{attrs: attributes("h"), value: []byte("k")}
			fb.failWith[tc.method] = tc.err
			if _, err := (&Service{bus: fb}).Get(context.Background(), "h"); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestOtherErrorsWrapped(t *testing.T) {
	fb := newFakeBus()
	fb.failWith[collectionIface+".CreateItem"] = errors.New("boom")
	err := (&Service{bus: fb}).Set(context.Background(), "h", "secret-value")
	if err == nil || errors.Is(err, ErrLocked) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoProvider) {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "secret-value") {
		t.Fatal("error contains the key")
	}
}

func TestCloseWithoutConnection(t *testing.T) {
	if err := (&Service{}).Close(); err != nil {
		t.Fatal(err)
	}
}
