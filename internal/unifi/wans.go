package unifi

import "context"

// WAN is one WAN interface (data-model.md § 2.11).
type WAN struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (n *WAN) validate(*enumWarner) error {
	if err := validateUUID("id", n.ID); err != nil {
		return err
	}
	return validateRequired("name", n.Name)
}

// ListWANs returns one page of WAN interfaces.
func (c *Client) ListWANs(ctx context.Context, o ListOptions) (Page[WAN], error) {
	return listPage[WAN](ctx, c, c.sitePath("wans"), o, identity[WAN])
}

// ScanWANs returns all WAN interfaces, up to ScanLimit.
func (c *Client) ScanWANs(ctx context.Context) ([]WAN, error) {
	items, _, err := scanAll[WAN](ctx, c, c.sitePath("wans"), "", identity[WAN])
	return items, err
}
