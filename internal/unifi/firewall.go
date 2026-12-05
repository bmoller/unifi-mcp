package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
)

// FirewallZone is one firewall zone (data-model.md § 2.8).
type FirewallZone struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	NetworkIDs []string `json:"networkIds"`
	Origin     string   `json:"origin,omitempty"`
}

type firewallZoneWire struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	NetworkIDs []string       `json:"networkIds"`
	Metadata   entityMetadata `json:"metadata"`
}

func (z *firewallZoneWire) validate(w *enumWarner) error {
	if err := validateUUID("id", z.ID); err != nil {
		return err
	}
	if err := validateRequired("name", z.Name); err != nil {
		return err
	}
	z.Metadata.check(w, "firewallZone.metadata.origin")
	return validateUUIDs("networkIds", z.NetworkIDs)
}

func (z firewallZoneWire) zone() FirewallZone {
	ids := z.NetworkIDs
	if ids == nil {
		ids = []string{}
	}
	return FirewallZone{ID: z.ID, Name: z.Name, NetworkIDs: ids, Origin: z.Metadata.Origin}
}

func validateUUIDs(field string, ids []string) error {
	for _, id := range ids {
		if err := validateUUID(field, id); err != nil {
			return err
		}
	}
	return nil
}

// PortItem is one port or port range of a port filter.
type PortItem struct {
	Type  string `json:"type"`
	Value *int   `json:"value,omitempty"`
	Start *int   `json:"start,omitempty"`
	Stop  *int   `json:"stop,omitempty"`
}

// PortFilter matches ports: explicit items or a traffic matching list.
type PortFilter struct {
	Type                  string     `json:"type"`
	MatchOpposite         bool       `json:"matchOpposite"`
	Items                 []PortItem `json:"items,omitempty"`
	TrafficMatchingListID string     `json:"trafficMatchingListId,omitempty"`
}

// IPItem is one IP address, subnet, or address range of an IP address filter.
type IPItem struct {
	Type  string `json:"type"`
	Value string `json:"value,omitempty"`
	Start string `json:"start,omitempty"`
	Stop  string `json:"stop,omitempty"`
}

// IPAddressFilter matches IP addresses: explicit items or a traffic matching list.
type IPAddressFilter struct {
	Type                  string   `json:"type"`
	MatchOpposite         bool     `json:"matchOpposite"`
	Items                 []IPItem `json:"items,omitempty"`
	TrafficMatchingListID string   `json:"trafficMatchingListId,omitempty"`
}

func validateListRef(field, id string) error {
	return validateOptionalUUID(field+".trafficMatchingListId", id)
}

// IDSetFilter matches a set of referenced IDs.
type IDSetFilter struct {
	IDs           []string `json:"ids"`
	MatchOpposite bool     `json:"matchOpposite"`
}

// TrafficFilter is a firewall policy source or destination traffic filter. Type selects which of
// the other fields are set.
type TrafficFilter struct {
	Type                   string           `json:"type"`
	PortFilter             *PortFilter      `json:"portFilter,omitempty"`
	IPAddressFilter        *IPAddressFilter `json:"ipAddressFilter,omitempty"`
	NetworkFilter          *IDSetFilter     `json:"networkFilter,omitempty"`
	VPNServerFilter        *IDSetFilter     `json:"vpnServerFilter,omitempty"`
	MACAddresses           []string         `json:"macAddresses,omitempty"`
	IPv6IID                string           `json:"ipv6Iid,omitempty"`
	IPv6IIDMatchOpposite   bool             `json:"ipv6IidMatchOpposite,omitempty"`
	Regions                []string         `json:"regions,omitempty"`
	SiteToSiteVPNTunnelID  string           `json:"siteToSiteVpnTunnelId,omitempty"`
	Domains                []string         `json:"domains,omitempty"`
	ApplicationIDs         []int            `json:"applicationIds,omitempty"`
	ApplicationCategoryIDs []int            `json:"applicationCategoryIds,omitempty"`
}

type trafficFilterWire struct {
	Type            string           `json:"type"`
	PortFilter      *PortFilter      `json:"portFilter"`
	IPAddressFilter *IPAddressFilter `json:"ipAddressFilter"`
	NetworkFilter   *struct {
		NetworkIDs    []string `json:"networkIds"`
		MatchOpposite bool     `json:"matchOpposite"`
	} `json:"networkFilter"`
	VPNServerFilter *struct {
		VPNServerIDs  []string `json:"vpnServerIds"`
		MatchOpposite bool     `json:"matchOpposite"`
	} `json:"vpnServerFilter"`
	// macAddressFilter is a string in some variants and an object in the MAC_ADDRESS variant.
	MACAddressFilter json.RawMessage `json:"macAddressFilter"`
	IPv6IIDFilter    *struct {
		IPv6IID       string `json:"ipv6Iid"`
		MatchOpposite bool   `json:"matchOpposite"`
	} `json:"ipv6IidFilter"`
	RegionFilter *struct {
		Regions []string `json:"regions"`
	} `json:"regionFilter"`
	SiteToSiteVPNTunnelFilter *struct {
		ID string `json:"siteToSiteVpnTunnelId"`
	} `json:"siteToSiteVpnTunnelFilter"`
	DomainFilter *struct {
		Domains []string `json:"domains"`
	} `json:"domainFilter"`
	ApplicationFilter *struct {
		IDs []int `json:"applicationIds"`
	} `json:"applicationFilter"`
	ApplicationCategoryFilter *struct {
		IDs []int `json:"applicationCategoryIds"`
	} `json:"applicationCategoryFilter"`
}

func (f *trafficFilterWire) filter(field string) (*TrafficFilter, error) {
	if f == nil {
		return nil, nil
	}
	if err := validateRequired(field+".type", f.Type); err != nil {
		return nil, err
	}
	out := &TrafficFilter{Type: f.Type, PortFilter: f.PortFilter, IPAddressFilter: f.IPAddressFilter}
	if p := f.PortFilter; p != nil {
		if err := validateListRef(field+".portFilter", p.TrafficMatchingListID); err != nil {
			return nil, err
		}
	}
	if a := f.IPAddressFilter; a != nil {
		if err := validateListRef(field+".ipAddressFilter", a.TrafficMatchingListID); err != nil {
			return nil, err
		}
	}
	if n := f.NetworkFilter; n != nil {
		if err := validateUUIDs(field+".networkFilter.networkIds", n.NetworkIDs); err != nil {
			return nil, err
		}
		out.NetworkFilter = &IDSetFilter{IDs: n.NetworkIDs, MatchOpposite: n.MatchOpposite}
	}
	if v := f.VPNServerFilter; v != nil {
		if err := validateUUIDs(field+".vpnServerFilter.vpnServerIds", v.VPNServerIDs); err != nil {
			return nil, err
		}
		out.VPNServerFilter = &IDSetFilter{IDs: v.VPNServerIDs, MatchOpposite: v.MatchOpposite}
	}
	macs, err := decodeMACFilter(f.MACAddressFilter)
	if err != nil {
		return nil, fmt.Errorf("%s.macAddressFilter: %w", field, err)
	}
	out.MACAddresses = macs
	if f.IPv6IIDFilter != nil {
		out.IPv6IID, out.IPv6IIDMatchOpposite = f.IPv6IIDFilter.IPv6IID, f.IPv6IIDFilter.MatchOpposite
	}
	if f.RegionFilter != nil {
		out.Regions = f.RegionFilter.Regions
	}
	if f.SiteToSiteVPNTunnelFilter != nil {
		if err := validateUUID(field+".siteToSiteVpnTunnelId", f.SiteToSiteVPNTunnelFilter.ID); err != nil {
			return nil, err
		}
		out.SiteToSiteVPNTunnelID = f.SiteToSiteVPNTunnelFilter.ID
	}
	if f.DomainFilter != nil {
		out.Domains = f.DomainFilter.Domains
	}
	if f.ApplicationFilter != nil {
		out.ApplicationIDs = f.ApplicationFilter.IDs
	}
	if f.ApplicationCategoryFilter != nil {
		out.ApplicationCategoryIDs = f.ApplicationCategoryFilter.IDs
	}
	return out, nil
}

// decodeMACFilter accepts a single MAC address string or an object with a macAddresses array,
// and returns normalized addresses.
func decodeMACFilter(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var list []string
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		list = []string{one}
	} else {
		var obj struct {
			MACAddresses []string `json:"macAddresses"`
		}
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, errors.New("unexpected shape")
		}
		list = obj.MACAddresses
	}
	for i := range list {
		if err := normalizeMACField("macAddress", &list[i], true); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// FirewallPolicy is one firewall policy (data-model.md § 2.8).
type FirewallPolicy struct {
	ID                       string         `json:"id"`
	Name                     string         `json:"name"`
	Description              string         `json:"description,omitempty"`
	Enabled                  bool           `json:"enabled"`
	Index                    int            `json:"index"`
	ActionType               string         `json:"actionType"`
	SourceZoneID             string         `json:"sourceZoneId"`
	DestinationZoneID        string         `json:"destinationZoneId"`
	SourceTrafficFilter      *TrafficFilter `json:"sourceTrafficFilter,omitempty"`
	DestinationTrafficFilter *TrafficFilter `json:"destinationTrafficFilter,omitempty"`
	IPVersion                string         `json:"ipVersion,omitempty"`
	ConnectionStates         []string       `json:"connectionStates,omitempty"`
	IPsecFilter              string         `json:"ipsecFilter,omitempty"`
	LoggingEnabled           bool           `json:"loggingEnabled"`
	Origin                   string         `json:"origin,omitempty"`
}

type firewallEndpointWire struct {
	ZoneID        string             `json:"zoneId"`
	TrafficFilter *trafficFilterWire `json:"trafficFilter"`
}

type firewallPolicyWire struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Index       int    `json:"index"`
	Action      struct {
		Type string `json:"type"`
	} `json:"action"`
	Source          firewallEndpointWire `json:"source"`
	Destination     firewallEndpointWire `json:"destination"`
	IPProtocolScope struct {
		IPVersion string `json:"ipVersion"`
	} `json:"ipProtocolScope"`
	ConnectionStateFilter []string       `json:"connectionStateFilter"`
	IPsecFilter           string         `json:"ipsecFilter"`
	LoggingEnabled        bool           `json:"loggingEnabled"`
	Metadata              entityMetadata `json:"metadata"`

	// out is set by validate, which runs before conversion.
	out FirewallPolicy
}

func (p *firewallPolicyWire) validate(w *enumWarner) error {
	if err := validateUUID("id", p.ID); err != nil {
		return err
	}
	if err := validateRequired("name", p.Name); err != nil {
		return err
	}
	if err := validateRequired("action.type", p.Action.Type); err != nil {
		return err
	}
	w.check("firewallPolicy.action.type", p.Action.Type, "ALLOW", "BLOCK", "REJECT")
	if err := validateUUID("source.zoneId", p.Source.ZoneID); err != nil {
		return err
	}
	if err := validateUUID("destination.zoneId", p.Destination.ZoneID); err != nil {
		return err
	}
	w.check("firewallPolicy.ipProtocolScope.ipVersion", p.IPProtocolScope.IPVersion, "IPV4", "IPV6", "IPV4_AND_IPV6")
	for _, s := range p.ConnectionStateFilter {
		w.check("firewallPolicy.connectionStateFilter", s, "NEW", "INVALID", "ESTABLISHED", "RELATED")
	}
	w.check("firewallPolicy.ipsecFilter", p.IPsecFilter, "MATCH_ENCRYPTED", "MATCH_NOT_ENCRYPTED")
	p.Metadata.check(w, "firewallPolicy.metadata.origin")
	src, err := p.Source.TrafficFilter.filter("source.trafficFilter")
	if err != nil {
		return err
	}
	dst, err := p.Destination.TrafficFilter.filter("destination.trafficFilter")
	if err != nil {
		return err
	}
	p.out = FirewallPolicy{
		ID: p.ID, Name: p.Name, Description: p.Description, Enabled: p.Enabled, Index: p.Index,
		ActionType: p.Action.Type, SourceZoneID: p.Source.ZoneID, DestinationZoneID: p.Destination.ZoneID,
		SourceTrafficFilter: src, DestinationTrafficFilter: dst, IPVersion: p.IPProtocolScope.IPVersion,
		ConnectionStates: p.ConnectionStateFilter, IPsecFilter: p.IPsecFilter,
		LoggingEnabled: p.LoggingEnabled, Origin: p.Metadata.Origin,
	}
	return nil
}

func (p firewallPolicyWire) policy() FirewallPolicy { return p.out }

// FirewallPolicyOrder is the evaluation order of the user-defined policies between two zones.
type FirewallPolicyOrder struct {
	SourceZoneID        string   `json:"sourceZoneId"`
	DestinationZoneID   string   `json:"destinationZoneId"`
	BeforeSystemDefined []string `json:"beforeSystemDefined"`
	AfterSystemDefined  []string `json:"afterSystemDefined"`
}

type policyOrderWire struct {
	Ordered struct {
		Before []string `json:"beforeSystemDefined"`
		After  []string `json:"afterSystemDefined"`
	} `json:"orderedFirewallPolicyIds"`
}

func (o *policyOrderWire) validate(*enumWarner) error {
	if err := validateUUIDs("beforeSystemDefined", o.Ordered.Before); err != nil {
		return err
	}
	return validateUUIDs("afterSystemDefined", o.Ordered.After)
}

// FilterUUIDEq returns the API filter expression property.eq(uuid). id must be a validated UUID.
func FilterUUIDEq(property, id string) string {
	return property + ".eq(" + id + ")"
}

// FilterAnd joins filter expressions with the API and() function. Empty expressions are skipped.
func FilterAnd(exprs ...string) string {
	var parts []string
	for _, e := range exprs {
		if e != "" {
			parts = append(parts, e)
		}
	}
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	out := "and("
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out + ")"
}

// ListFirewallZones returns one page of firewall zones.
func (c *Client) ListFirewallZones(ctx context.Context, o ListOptions) (Page[FirewallZone], error) {
	return listPage[firewallZoneWire](ctx, c, c.sitePath("firewall", "zones"), o, firewallZoneWire.zone)
}

// ListFirewallPolicies returns one page of firewall policies. o.Filter must be built only from
// validated UUIDs with FilterUUIDEq and FilterAnd.
func (c *Client) ListFirewallPolicies(ctx context.Context, o ListOptions) (Page[FirewallPolicy], error) {
	return listPage[firewallPolicyWire](ctx, c, c.sitePath("firewall", "policies"), o, firewallPolicyWire.policy)
}

// GetFirewallPolicyOrder returns the policy order between two zones. Both IDs must be validated
// UUIDs.
func (c *Client) GetFirewallPolicyOrder(ctx context.Context, sourceZoneID, destinationZoneID string) (FirewallPolicyOrder, error) {
	var w policyOrderWire
	q := url.Values{}
	q.Set("sourceFirewallZoneId", sourceZoneID)
	q.Set("destinationFirewallZoneId", destinationZoneID)
	if err := c.get(ctx, c.sitePath("firewall", "policies", "ordering"), q, &w, false); err != nil {
		return FirewallPolicyOrder{}, err
	}
	out := FirewallPolicyOrder{
		SourceZoneID: sourceZoneID, DestinationZoneID: destinationZoneID,
		BeforeSystemDefined: w.Ordered.Before, AfterSystemDefined: w.Ordered.After,
	}
	if out.BeforeSystemDefined == nil {
		out.BeforeSystemDefined = []string{}
	}
	if out.AfterSystemDefined == nil {
		out.AfterSystemDefined = []string{}
	}
	return out, nil
}
