package secret

import (
	"context"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
)

const (
	serviceName       = "org.freedesktop.secrets"
	servicePath       = dbus.ObjectPath("/org/freedesktop/secrets")
	serviceIface      = "org.freedesktop.Secret.Service"
	collectionIface   = "org.freedesktop.Secret.Collection"
	itemIface         = "org.freedesktop.Secret.Item"
	sessionIface      = "org.freedesktop.Secret.Session"
	errIsLocked       = "org.freedesktop.Secret.Error.IsLocked"
	errNoSuchObject   = "org.freedesktop.Secret.Error.NoSuchObject"
	errServiceUnknown = "org.freedesktop.DBus.Error.ServiceUnknown"
	errNameHasNoOwner = "org.freedesktop.DBus.Error.NameHasNoOwner"
	noPrompt          = dbus.ObjectPath("/")
	application       = "unifi-mcp"
)

var (
	// ErrNoProvider reports that no Secret Service provider is available on the session bus.
	ErrNoProvider = errors.New("no Secret Service provider is available on the D-Bus session bus; start one (for example GNOME Keyring or KeePassXC)")
	// ErrLocked reports that the secret store must be unlocked first.
	ErrLocked = errors.New("the secret store is locked; unlock it and try again")
	// ErrNotFound reports that no API key is stored for the controller.
	ErrNotFound = errors.New("no API key is stored for this controller; run 'unifi-mcp setup'")
)

// Store saves and reads the controller API key.
type Store interface {
	Get(ctx context.Context, host string) (string, error)
	Set(ctx context.Context, host, key string) error
}

// bus is the small part of a D-Bus connection that the Secret Service client uses.
type bus interface {
	call(ctx context.Context, path dbus.ObjectPath, method string, args []any, out ...any) error
	property(path dbus.ObjectPath, name string) (dbus.Variant, error)
}

// wireSecret is the Secret Service "Secret" structure (oayays).
type wireSecret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// Service is a Store backed by the freedesktop.org Secret Service API.
type Service struct {
	bus   bus
	close func() error
}

// Connect opens a private connection to the D-Bus session bus.
func Connect() (*Service, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoProvider, err)
	}
	return &Service{bus: dbusBus{conn: conn}, close: conn.Close}, nil
}

// Close closes the bus connection.
func (s *Service) Close() error {
	if s.close == nil {
		return nil
	}
	return s.close()
}

// Get returns the API key stored for host.
func (s *Service) Get(ctx context.Context, host string) (string, error) {
	coll, err := s.defaultCollection(ctx)
	if err != nil {
		return "", err
	}
	var items []dbus.ObjectPath
	if err := s.bus.call(ctx, coll, collectionIface+".SearchItems", []any{attributes(host)}, &items); err != nil {
		return "", mapError(err)
	}
	if len(items) == 0 {
		return "", ErrNotFound
	}
	session, err := s.openSession(ctx)
	if err != nil {
		return "", err
	}
	defer s.closeSession(ctx, session)
	var sec wireSecret
	if err := s.bus.call(ctx, items[0], itemIface+".GetSecret", []any{session}, &sec); err != nil {
		return "", mapError(err)
	}
	if len(sec.Value) == 0 {
		return "", ErrNotFound
	}
	return string(sec.Value), nil
}

// Set stores key for host, replacing an existing item for the same host.
func (s *Service) Set(ctx context.Context, host, key string) error {
	coll, err := s.defaultCollection(ctx)
	if err != nil {
		return err
	}
	session, err := s.openSession(ctx)
	if err != nil {
		return err
	}
	defer s.closeSession(ctx, session)
	props := map[string]dbus.Variant{
		itemIface + ".Label":      dbus.MakeVariant("UniFi MCP API key (" + host + ")"),
		itemIface + ".Attributes": dbus.MakeVariant(attributes(host)),
	}
	sec := wireSecret{Session: session, Value: []byte(key), ContentType: "text/plain"}
	var item, prompt dbus.ObjectPath
	if err := s.bus.call(ctx, coll, collectionIface+".CreateItem", []any{props, sec, true}, &item, &prompt); err != nil {
		return mapError(err)
	}
	if prompt != noPrompt {
		return ErrLocked
	}
	return nil
}

func (s *Service) defaultCollection(ctx context.Context) (dbus.ObjectPath, error) {
	var coll dbus.ObjectPath
	if err := s.bus.call(ctx, servicePath, serviceIface+".ReadAlias", []any{"default"}, &coll); err != nil {
		return "", mapError(err)
	}
	if coll == noPrompt || coll == "" {
		return "", fmt.Errorf("%w: the secret store has no default collection", ErrNoProvider)
	}
	locked, err := s.bus.property(coll, collectionIface+".Locked")
	if err != nil {
		return "", mapError(err)
	}
	if b, ok := locked.Value().(bool); !ok || b {
		return "", ErrLocked
	}
	return coll, nil
}

// openSession uses the "plain" algorithm; research R4 explains why.
func (s *Service) openSession(ctx context.Context) (dbus.ObjectPath, error) {
	var output dbus.Variant
	var session dbus.ObjectPath
	if err := s.bus.call(ctx, servicePath, serviceIface+".OpenSession", []any{"plain", dbus.MakeVariant("")}, &output, &session); err != nil {
		return "", mapError(err)
	}
	return session, nil
}

func (s *Service) closeSession(ctx context.Context, session dbus.ObjectPath) {
	_ = s.bus.call(ctx, session, sessionIface+".Close", nil)
}

func attributes(host string) map[string]string {
	return map[string]string{"application": application, "host": host}
}

func mapError(err error) error {
	var de dbus.Error
	if errors.As(err, &de) {
		switch de.Name {
		case errServiceUnknown, errNameHasNoOwner:
			return fmt.Errorf("%w: %v", ErrNoProvider, err)
		case errIsLocked:
			return ErrLocked
		case errNoSuchObject:
			return ErrNotFound
		}
	}
	var dep *dbus.Error
	if errors.As(err, &dep) {
		return mapError(*dep)
	}
	return fmt.Errorf("secret store: %w", err)
}

type dbusBus struct {
	conn *dbus.Conn
}

func (b dbusBus) call(ctx context.Context, path dbus.ObjectPath, method string, args []any, out ...any) error {
	return b.conn.Object(serviceName, path).CallWithContext(ctx, method, 0, args...).Store(out...)
}

func (b dbusBus) property(path dbus.ObjectPath, name string) (dbus.Variant, error) {
	return b.conn.Object(serviceName, path).GetProperty(name)
}
