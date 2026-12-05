package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

func registerStatistics(s *mcp.Server, d *Deps) {
	addTool(s, "get_device_statistics",
		"Get the latest statistics of one device: uptime, CPU and memory utilization, load "+
			"averages, heartbeat times, uplink transmit and receive rates, and transmit retry "+
			"percentage for each radio. A statistic that the controller does not report is omitted, "+
			"not set to zero. Does not change the network.",
		inputSchema[deviceIDArgs](),
		func(ctx context.Context, in deviceIDArgs) (unifi.DeviceStatistics, error) {
			if err := requireUUID("device_id", in.DeviceID); err != nil {
				return unifi.DeviceStatistics{}, err
			}
			return d.Client.GetDeviceStatistics(ctx, in.DeviceID)
		})
}
