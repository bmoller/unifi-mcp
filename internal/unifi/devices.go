package unifi

import (
	"context"
	"fmt"
)

// DeviceStates are the device states in the API contract.
var DeviceStates = []string{
	"ONLINE", "OFFLINE", "PENDING_ADOPTION", "UPDATING", "GETTING_READY", "ADOPTING", "DELETING",
	"CONNECTION_INTERRUPTED", "ISOLATED", "U5G_INCORRECT_TOPOLOGY",
}

// Device is an adopted device from the device list (data-model.md § 2.2, overview fields).
type Device struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Model             string   `json:"model"`
	MACAddress        string   `json:"macAddress"`
	IPAddress         string   `json:"ipAddress,omitempty"`
	State             string   `json:"state"`
	Supported         bool     `json:"supported"`
	FirmwareVersion   string   `json:"firmwareVersion,omitempty"`
	FirmwareUpdatable bool     `json:"firmwareUpdatable"`
	Features          []string `json:"features"`
}

func validateDeviceCommon(w *enumWarner, id, name, model string, mac *string, ip, state string) error {
	if err := validateUUID("id", id); err != nil {
		return err
	}
	if err := validateRequired("name", name); err != nil {
		return err
	}
	if err := validateRequired("model", model); err != nil {
		return err
	}
	if err := normalizeMACField("macAddress", mac, true); err != nil {
		return err
	}
	// The contract marks ipAddress as required, but a device that has not reported in can lack one.
	if err := validateIP("ipAddress", ip, false); err != nil {
		return err
	}
	if err := validateRequired("state", state); err != nil {
		return err
	}
	w.check("device.state", state, DeviceStates...)
	return nil
}

func (d *Device) validate(w *enumWarner) error {
	if err := validateDeviceCommon(w, d.ID, d.Name, d.Model, &d.MACAddress, d.IPAddress, d.State); err != nil {
		return err
	}
	if d.Features == nil {
		d.Features = []string{}
	}
	for _, f := range d.Features {
		w.check("device.features", f, "switching", "accessPoint", "gateway")
	}
	return nil
}

// Port is one physical port of a device.
type Port struct {
	Idx          int      `json:"idx"`
	State        string   `json:"state"`
	Connector    string   `json:"connector"`
	MaxSpeedMbps int      `json:"maxSpeedMbps"`
	SpeedMbps    *int     `json:"speedMbps,omitempty"`
	PoE          *PortPoE `json:"poe,omitempty"`
}

// PortPoE is the PoE state of a port.
type PortPoE struct {
	Enabled bool   `json:"enabled"`
	State   string `json:"state"`
}

// Radio is one wireless radio of a device.
type Radio struct {
	FrequencyGHz    float64 `json:"frequencyGHz"`
	WLANStandard    string  `json:"wlanStandard"`
	Channel         *int    `json:"channel,omitempty"`
	ChannelWidthMHz int     `json:"channelWidthMHz"`
	TxPowerMode     string  `json:"txPowerMode"`
}

// DeviceDetail is one adopted device with detail fields (data-model.md § 2.2).
type DeviceDetail struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Model             string  `json:"model"`
	MACAddress        string  `json:"macAddress"`
	IPAddress         string  `json:"ipAddress,omitempty"`
	State             string  `json:"state"`
	Supported         bool    `json:"supported"`
	FirmwareVersion   string  `json:"firmwareVersion,omitempty"`
	FirmwareUpdatable bool    `json:"firmwareUpdatable"`
	UplinkDeviceID    string  `json:"uplinkDeviceId,omitempty"`
	AdoptedAt         string  `json:"adoptedAt,omitempty"`
	Ports             []Port  `json:"ports"`
	Radios            []Radio `json:"radios"`
}

// deviceDetailWire is the API shape of the device detail response.
type deviceDetailWire struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Model             string `json:"model"`
	MACAddress        string `json:"macAddress"`
	IPAddress         string `json:"ipAddress"`
	State             string `json:"state"`
	Supported         bool   `json:"supported"`
	FirmwareVersion   string `json:"firmwareVersion"`
	FirmwareUpdatable bool   `json:"firmwareUpdatable"`
	AdoptedAt         string `json:"adoptedAt"`
	Uplink            *struct {
		DeviceID string `json:"deviceId"`
	} `json:"uplink"`
	Interfaces struct {
		Ports  []Port  `json:"ports"`
		Radios []Radio `json:"radios"`
	} `json:"interfaces"`
}

func (d *deviceDetailWire) validate(w *enumWarner) error {
	if err := validateDeviceCommon(w, d.ID, d.Name, d.Model, &d.MACAddress, d.IPAddress, d.State); err != nil {
		return err
	}
	if d.Uplink != nil {
		if err := validateUUID("uplink.deviceId", d.Uplink.DeviceID); err != nil {
			return err
		}
	}
	if err := validateTime("adoptedAt", d.AdoptedAt); err != nil {
		return err
	}
	for i, p := range d.Interfaces.Ports {
		if p.Idx < 1 {
			return fmt.Errorf("interfaces.ports[%d].idx must be 1 or more", i)
		}
		w.check("port.state", p.State, "UP", "DOWN", "UNKNOWN")
		w.check("port.connector", p.Connector, "RJ45", "SFP", "SFPPLUS", "SFP28", "QSFP28")
		if p.PoE != nil {
			w.check("port.poe.state", p.PoE.State, "UP", "DOWN", "LIMITED", "UNKNOWN")
		}
	}
	for _, r := range d.Interfaces.Radios {
		w.check("radio.wlanStandard", r.WLANStandard,
			"802.11a", "802.11b", "802.11g", "802.11n", "802.11ac", "802.11ax", "802.11be", "802.11ah")
		w.check("radio.txPowerMode", r.TxPowerMode, "AUTO", "LOW", "MEDIUM", "HIGH", "CUSTOM", "DISABLED")
	}
	return nil
}

func (d *deviceDetailWire) detail() DeviceDetail {
	out := DeviceDetail{
		ID: d.ID, Name: d.Name, Model: d.Model, MACAddress: d.MACAddress, IPAddress: d.IPAddress,
		State: d.State, Supported: d.Supported, FirmwareVersion: d.FirmwareVersion,
		FirmwareUpdatable: d.FirmwareUpdatable, AdoptedAt: d.AdoptedAt,
		Ports: d.Interfaces.Ports, Radios: d.Interfaces.Radios,
	}
	if d.Uplink != nil {
		out.UplinkDeviceID = d.Uplink.DeviceID
	}
	if out.Ports == nil {
		out.Ports = []Port{}
	}
	if out.Radios == nil {
		out.Radios = []Radio{}
	}
	return out
}

// ListDevices returns one page of adopted devices.
func (c *Client) ListDevices(ctx context.Context, o ListOptions) (Page[Device], error) {
	return listPage[Device](ctx, c, c.sitePath("devices"), o, identity[Device])
}

// ScanDevices returns all devices that match filter, up to ScanLimit.
func (c *Client) ScanDevices(ctx context.Context, filter string) ([]Device, bool, error) {
	return scanAll[Device](ctx, c, c.sitePath("devices"), filter, identity[Device])
}

// GetDevice returns one adopted device with detail fields.
func (c *Client) GetDevice(ctx context.Context, id string) (DeviceDetail, error) {
	var d deviceDetailWire
	if err := c.get(ctx, c.sitePath("devices", id), nil, &d, false); err != nil {
		return DeviceDetail{}, err
	}
	return d.detail(), nil
}
