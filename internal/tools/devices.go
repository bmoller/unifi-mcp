package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

type listDevicesArgs struct {
	PageArgs
	State string `json:"state,omitempty" jsonschema:"Return only devices in this state."`
	LookupArgs
}

type deviceIDArgs struct {
	DeviceID string `json:"device_id" jsonschema:"Device ID (UUID) from list_devices."`
}

func deviceKeys(d unifi.Device) (name, mac, ip string) { return d.Name, d.MACAddress, d.IPAddress }

func registerDevices(s *mcp.Server, d *Deps) {
	listSchema := inputSchema[listDevicesArgs]()
	listSchema.Properties["state"].Enum = enumValues(unifi.DeviceStates)
	addTool(s, "list_devices",
		"List adopted UniFi devices (gateways, switches, access points) with name, model, MAC, IP, "+
			"state, firmware version, and whether a firmware update is available. Paged with offset "+
			"and limit. Optional state filter. Optional lookup by mac, ip, or name (at most one); a "+
			"lookup reads up to 1000 devices and sets truncated when more exist. Does not change the network.",
		listSchema,
		func(ctx context.Context, in listDevicesArgs) (unifi.Page[unifi.Device], error) {
			o, err := in.options()
			if err != nil {
				return unifi.Page[unifi.Device]{}, err
			}
			l, err := in.parse()
			if err != nil {
				return unifi.Page[unifi.Device]{}, err
			}
			if err := requireEnum("state", in.State, unifi.DeviceStates...); err != nil {
				return unifi.Page[unifi.Device]{}, err
			}
			if in.State != "" {
				o.Filter = unifi.FilterEq("state", in.State)
			}
			return listWithLookup(o, l,
				func(o unifi.ListOptions) (unifi.Page[unifi.Device], error) { return d.Client.ListDevices(ctx, o) },
				func(f string) ([]unifi.Device, bool, error) { return d.Client.ScanDevices(ctx, f) },
				deviceKeys)
		})

	addTool(s, "get_device",
		"Get one adopted UniFi device by ID, with uplink device ID, adoption time, ports (state, "+
			"connector, speed, PoE), and radios (band, standard, channel, width, transmit power mode). "+
			"Does not change the network.",
		inputSchema[deviceIDArgs](),
		func(ctx context.Context, in deviceIDArgs) (unifi.DeviceDetail, error) {
			if err := requireUUID("device_id", in.DeviceID); err != nil {
				return unifi.DeviceDetail{}, err
			}
			return d.Client.GetDevice(ctx, in.DeviceID)
		})
}

func enumValues(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}
