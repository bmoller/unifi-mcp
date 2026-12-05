package unifi

import (
	"context"
	"fmt"
)

// ACLEndpointFilter is an ACL rule source or destination filter. Type selects which of the other
// fields are set.
type ACLEndpointFilter struct {
	Type                 string   `json:"type"`
	NetworkIDs           []string `json:"networkIds,omitempty"`
	IPAddressesOrSubnets []string `json:"ipAddressesOrSubnets,omitempty"`
	Ports                []int    `json:"ports,omitempty"`
	MACAddresses         []string `json:"macAddresses,omitempty"`
	PrefixLength         *int     `json:"prefixLength,omitempty"`
}

type aclEndpointWire struct {
	Type                 string   `json:"type"`
	NetworkIDs           []string `json:"networkIds"`
	IPAddressesOrSubnets []string `json:"ipAddressesOrSubnets"`
	PortFilter           []int    `json:"portFilter"`
	MACAddresses         []string `json:"macAddresses"`
	PrefixLength         *int     `json:"prefixLength"`
}

func (e *aclEndpointWire) filter(field string) (*ACLEndpointFilter, error) {
	if e == nil {
		return nil, nil
	}
	if err := validateRequired(field+".type", e.Type); err != nil {
		return nil, err
	}
	if err := validateUUIDs(field+".networkIds", e.NetworkIDs); err != nil {
		return nil, err
	}
	for _, p := range e.PortFilter {
		if p < 1 || p > 65535 {
			return nil, fmt.Errorf("%s.portFilter: port %d is out of range", field, p)
		}
	}
	for i := range e.MACAddresses {
		if err := normalizeMACField(field+".macAddresses", &e.MACAddresses[i], true); err != nil {
			return nil, err
		}
	}
	return &ACLEndpointFilter{
		Type: e.Type, NetworkIDs: e.NetworkIDs, IPAddressesOrSubnets: e.IPAddressesOrSubnets,
		Ports: e.PortFilter, MACAddresses: e.MACAddresses, PrefixLength: e.PrefixLength,
	}, nil
}

// ACLRule is one switch ACL rule (data-model.md § 2.9).
type ACLRule struct {
	ID                 string             `json:"id"`
	Type               string             `json:"type"`
	Name               string             `json:"name"`
	Description        string             `json:"description,omitempty"`
	Enabled            bool               `json:"enabled"`
	Action             string             `json:"action"`
	Index              int                `json:"index"`
	SourceFilter       *ACLEndpointFilter `json:"sourceFilter,omitempty"`
	DestinationFilter  *ACLEndpointFilter `json:"destinationFilter,omitempty"`
	EnforcingDeviceIDs []string           `json:"enforcingDeviceIds,omitempty"`
	Protocols          []string           `json:"protocols,omitempty"`
	NetworkID          string             `json:"networkId,omitempty"`
	Origin             string             `json:"origin,omitempty"`
}

type aclRuleWire struct {
	ID                    string           `json:"id"`
	Type                  string           `json:"type"`
	Name                  string           `json:"name"`
	Description           string           `json:"description"`
	Enabled               bool             `json:"enabled"`
	Action                string           `json:"action"`
	Index                 int              `json:"index"`
	SourceFilter          *aclEndpointWire `json:"sourceFilter"`
	DestinationFilter     *aclEndpointWire `json:"destinationFilter"`
	EnforcingDeviceFilter *struct {
		DeviceIDs []string `json:"deviceIds"`
	} `json:"enforcingDeviceFilter"`
	ProtocolFilter  []string       `json:"protocolFilter"`
	NetworkIDFilter string         `json:"networkIdFilter"`
	Metadata        entityMetadata `json:"metadata"`

	// out is set by validate, which runs before conversion.
	out ACLRule
}

func (r *aclRuleWire) validate(w *enumWarner) error {
	if err := validateUUID("id", r.ID); err != nil {
		return err
	}
	if err := validateRequired("type", r.Type); err != nil {
		return err
	}
	w.check("aclRule.type", r.Type, "IPV4", "MAC")
	if err := validateRequired("name", r.Name); err != nil {
		return err
	}
	if err := validateRequired("action", r.Action); err != nil {
		return err
	}
	w.check("aclRule.action", r.Action, "ALLOW", "BLOCK")
	r.Metadata.check(w, "aclRule.metadata.origin")
	src, err := r.SourceFilter.filter("sourceFilter")
	if err != nil {
		return err
	}
	dst, err := r.DestinationFilter.filter("destinationFilter")
	if err != nil {
		return err
	}
	for _, p := range r.ProtocolFilter {
		w.check("aclRule.protocolFilter", p, "TCP", "UDP")
	}
	if err := validateOptionalUUID("networkIdFilter", r.NetworkIDFilter); err != nil {
		return err
	}
	r.out = ACLRule{
		ID: r.ID, Type: r.Type, Name: r.Name, Description: r.Description, Enabled: r.Enabled,
		Action: r.Action, Index: r.Index, SourceFilter: src, DestinationFilter: dst,
		Protocols: r.ProtocolFilter, NetworkID: r.NetworkIDFilter, Origin: r.Metadata.Origin,
	}
	if r.EnforcingDeviceFilter != nil {
		if err := validateUUIDs("enforcingDeviceFilter.deviceIds", r.EnforcingDeviceFilter.DeviceIDs); err != nil {
			return err
		}
		r.out.EnforcingDeviceIDs = r.EnforcingDeviceFilter.DeviceIDs
	}
	return nil
}

func (r aclRuleWire) rule() ACLRule { return r.out }

// ACLOrder is the evaluation order of ACL rules.
type ACLOrder struct {
	OrderedACLRuleIDs []string `json:"orderedAclRuleIds"`
}

func (o *ACLOrder) validate(*enumWarner) error {
	if o.OrderedACLRuleIDs == nil {
		o.OrderedACLRuleIDs = []string{}
	}
	return validateUUIDs("orderedAclRuleIds", o.OrderedACLRuleIDs)
}

// ListACLRules returns one page of ACL rules.
func (c *Client) ListACLRules(ctx context.Context, o ListOptions) (Page[ACLRule], error) {
	return listPage[aclRuleWire](ctx, c, c.sitePath("acl-rules"), o, aclRuleWire.rule)
}

// GetACLRuleOrder returns the ACL rule order.
func (c *Client) GetACLRuleOrder(ctx context.Context) (ACLOrder, error) {
	var o ACLOrder
	err := c.get(ctx, c.sitePath("acl-rules", "ordering"), nil, &o, false)
	return o, err
}
