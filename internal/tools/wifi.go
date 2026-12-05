package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

type wifiIDArgs struct {
	WifiBroadcastID string `json:"wifi_broadcast_id" jsonschema:"Wi-Fi broadcast ID (UUID) from list_wifi_broadcasts."`
}

func registerWifi(s *mcp.Server, d *Deps) {
	addListTool(s, "list_wifi_broadcasts",
		"List Wi-Fi broadcasts (SSIDs) with name, type, enabled flag, security type, network "+
			"(NATIVE, or SPECIFIC with networkId; use get_network for the VLAN), bands in GHz, and "+
			"hotspot type. For IOT_OPTIMIZED broadcasts, the controller does not report bands; this "+
			"server derives [2.4] because UniFi limits that type to 2.4 GHz."+pagingNote,
		d.Client.ListWifiBroadcasts)

	addTool(s, "get_wifi_broadcast",
		"Get one Wi-Fi broadcast by ID with the list fields plus hidden-name, client isolation, MAC "+
			"filter, security settings (PMF, fast roaming, rekey interval, SAE, RADIUS profile and NAS ID "+
			"reference), roaming and multicast options, basic data rates, and blackout schedule. "+
			"Bands are derived for IOT_OPTIMIZED broadcasts as in list_wifi_broadcasts. "+
			"Passphrases and preshared keys are never returned. Does not change the network.",
		inputSchema[wifiIDArgs](),
		func(ctx context.Context, in wifiIDArgs) (unifi.WifiBroadcastDetail, error) {
			if err := requireUUID("wifi_broadcast_id", in.WifiBroadcastID); err != nil {
				return unifi.WifiBroadcastDetail{}, err
			}
			return d.Client.GetWifiBroadcast(ctx, in.WifiBroadcastID)
		})
}
