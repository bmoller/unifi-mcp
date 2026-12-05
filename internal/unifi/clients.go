package unifi

import "context"

// ClientTypes are the client types in the API contract.
var ClientTypes = []string{"WIRED", "WIRELESS", "VPN", "TELEPORT"}

// ConnectedClient is one active client in one flat shape for all client types
// (data-model.md § 2.4). MACAddress and UplinkDeviceID apply only to WIRED and WIRELESS clients.
type ConnectedClient struct {
	ID             string `json:"id"`
	Type           string `json:"type"`
	Name           string `json:"name"`
	IPAddress      string `json:"ipAddress,omitempty"`
	ConnectedAt    string `json:"connectedAt,omitempty"`
	AccessType     string `json:"accessType,omitempty"`
	MACAddress     string `json:"macAddress,omitempty"`
	UplinkDeviceID string `json:"uplinkDeviceId,omitempty"`
}

// clientWire is the API shape of the type-discriminated client union.
type clientWire struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	IPAddress   string `json:"ipAddress"`
	ConnectedAt string `json:"connectedAt"`
	Access      struct {
		Type string `json:"type"`
	} `json:"access"`
	MACAddress     string `json:"macAddress"`
	UplinkDeviceID string `json:"uplinkDeviceId"`
}

func (c *clientWire) local() bool { return c.Type == "WIRED" || c.Type == "WIRELESS" }

func (c *clientWire) validate(w *enumWarner) error {
	if err := validateUUID("id", c.ID); err != nil {
		return err
	}
	if err := validateRequired("type", c.Type); err != nil {
		return err
	}
	w.check("client.type", c.Type, ClientTypes...)
	if err := validateRequired("name", c.Name); err != nil {
		return err
	}
	if err := validateIP("ipAddress", c.IPAddress, false); err != nil {
		return err
	}
	if err := validateTime("connectedAt", c.ConnectedAt); err != nil {
		return err
	}
	w.check("client.access.type", c.Access.Type, "GUEST", "DEFAULT")
	if !c.local() {
		return nil
	}
	if err := normalizeMACField("macAddress", &c.MACAddress, true); err != nil {
		return err
	}
	return validateUUID("uplinkDeviceId", c.UplinkDeviceID)
}

func (c clientWire) flat() ConnectedClient {
	out := ConnectedClient{
		ID: c.ID, Type: c.Type, Name: c.Name, IPAddress: c.IPAddress,
		ConnectedAt: c.ConnectedAt, AccessType: c.Access.Type,
	}
	if c.local() {
		out.MACAddress, out.UplinkDeviceID = c.MACAddress, c.UplinkDeviceID
	}
	return out
}

// ListClients returns one page of active clients.
func (c *Client) ListClients(ctx context.Context, o ListOptions) (Page[ConnectedClient], error) {
	return listPage[clientWire](ctx, c, c.sitePath("clients"), o, clientWire.flat)
}

// ScanClients returns all clients that match filter, up to ScanLimit.
func (c *Client) ScanClients(ctx context.Context, filter string) ([]ConnectedClient, bool, error) {
	return scanAll[clientWire](ctx, c, c.sitePath("clients"), filter, clientWire.flat)
}

// GetClient returns one active client.
func (c *Client) GetClient(ctx context.Context, id string) (ConnectedClient, error) {
	var w clientWire
	if err := c.get(ctx, c.sitePath("clients", id), nil, &w, false); err != nil {
		return ConnectedClient{}, err
	}
	return w.flat(), nil
}

// CountClientsByType returns the number of active clients of type t. t must be one of ClientTypes.
func (c *Client) CountClientsByType(ctx context.Context, t string) (int64, error) {
	p, err := listPage[clientWire](ctx, c, c.sitePath("clients"),
		ListOptions{Limit: 0, Filter: FilterEq("type", t)}, clientWire.flat)
	return p.TotalCount, err
}
