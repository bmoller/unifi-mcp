package unifi

import (
	"context"
)

// The Wi-Fi detail response contains securityConfiguration.passphrase and
// securityConfiguration.presharedKeys. No type in this file declares them, so encoding/json drops
// them at decode time and they cannot reach tool output or logs (research.md R8).

// WifiBroadcast is one Wi-Fi broadcast (SSID) from the list (data-model.md § 2.7).
type WifiBroadcast struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	Enabled        bool      `json:"enabled"`
	SecurityType   string    `json:"securityType"`
	NetworkType    string    `json:"networkType,omitempty"`
	NetworkID      string    `json:"networkId,omitempty"`
	FrequenciesGHz []float64 `json:"frequenciesGHz,omitempty"`
	HotspotType    string    `json:"hotspotType,omitempty"`
}

type wifiNetworkRef struct {
	Type      string `json:"type"`
	NetworkID string `json:"networkId"`
}

// wifiSecurityWire declares only the non-secret security fields.
type wifiSecurityWire struct {
	Type                      string `json:"type"`
	PMFMode                   string `json:"pmfMode"`
	FastRoamingEnabled        *bool  `json:"fastRoamingEnabled"`
	WPA3FastRoamingEnabled    *bool  `json:"wpa3FastRoamingEnabled"`
	GroupRekeyIntervalSeconds *int   `json:"groupRekeyIntervalSeconds"`
	SecurityMode              string `json:"securityMode"`
	SAEConfiguration          *struct {
		AnticloggingThresholdSeconds int `json:"anticloggingThresholdSeconds"`
		SyncTimeSeconds              int `json:"syncTimeSeconds"`
	} `json:"saeConfiguration"`
	Encryption          string `json:"encryption"`
	RadiusConfiguration *struct {
		ProfileID string `json:"profileId"`
		NASID     struct {
			Type   string `json:"type"`
			Source string `json:"source"`
			Value  string `json:"value"`
		} `json:"nasId"`
		MACAuthenticationConfiguration *struct {
			MACAddressFormat string `json:"macAddressFormat"`
		} `json:"macAuthenticationConfiguration"`
	} `json:"radiusConfiguration"`
}

type wifiWire struct {
	ID                    string           `json:"id"`
	Name                  string           `json:"name"`
	Type                  string           `json:"type"`
	Enabled               bool             `json:"enabled"`
	Network               *wifiNetworkRef  `json:"network"`
	SecurityConfiguration wifiSecurityWire `json:"securityConfiguration"`
	FrequenciesGHz        []float64        `json:"broadcastingFrequenciesGHz"`
	HotspotConfiguration  *struct {
		Type string `json:"type"`
	} `json:"hotspotConfiguration"`

	HideName                            *bool `json:"hideName"`
	ClientIsolationEnabled              *bool `json:"clientIsolationEnabled"`
	BandSteeringEnabled                 *bool `json:"bandSteeringEnabled"`
	BSSTransitionEnabled                *bool `json:"bssTransitionEnabled"`
	MLOEnabled                          *bool `json:"mloEnabled"`
	ARPProxyEnabled                     *bool `json:"arpProxyEnabled"`
	AdvertiseDeviceName                 *bool `json:"advertiseDeviceName"`
	UAPSDEnabled                        *bool `json:"uapsdEnabled"`
	MulticastToUnicastConversionEnabled *bool `json:"multicastToUnicastConversionEnabled"`
	ClientFilteringPolicy               *struct {
		Action           string   `json:"action"`
		MACAddressFilter []string `json:"macAddressFilter"`
	} `json:"clientFilteringPolicy"`
	MulticastFilteringPolicy *struct {
		Action string `json:"action"`
	} `json:"multicastFilteringPolicy"`
	MDNSProxyConfiguration *struct {
		Mode string `json:"mode"`
	} `json:"mdnsProxyConfiguration"`
	BasicDataRateKbps             *BasicDataRates `json:"basicDataRateKbpsByFrequencyGHz"`
	BlackoutScheduleConfiguration *struct {
		Days []BlackoutDay `json:"days"`
	} `json:"blackoutScheduleConfiguration"`
}

var wifiSecurityTypes = []string{
	"OPEN", "WPA2_PERSONAL", "WPA3_PERSONAL", "WPA2_WPA3_PERSONAL",
	"WPA2_ENTERPRISE", "WPA3_ENTERPRISE", "WPA2_WPA3_ENTERPRISE",
}

func (b *wifiWire) validate(w *enumWarner) error {
	if err := validateUUID("id", b.ID); err != nil {
		return err
	}
	if err := validateRequired("name", b.Name); err != nil {
		return err
	}
	if err := validateRequired("type", b.Type); err != nil {
		return err
	}
	w.check("wifi.type", b.Type, "STANDARD", "IOT_OPTIMIZED")
	if err := validateRequired("securityConfiguration.type", b.SecurityConfiguration.Type); err != nil {
		return err
	}
	w.check("wifi.securityConfiguration.type", b.SecurityConfiguration.Type, wifiSecurityTypes...)
	if b.Network != nil {
		w.check("wifi.network.type", b.Network.Type, "NATIVE", "SPECIFIC")
		if err := validateOptionalUUID("network.networkId", b.Network.NetworkID); err != nil {
			return err
		}
	}
	if r := b.SecurityConfiguration.RadiusConfiguration; r != nil {
		if err := validateUUID("radiusConfiguration.profileId", r.ProfileID); err != nil {
			return err
		}
		w.check("wifi.radiusConfiguration.nasId.type", r.NASID.Type, "DERIVED", "USER_DEFINED")
		if r.NASID.Type == "DERIVED" {
			w.check("wifi.radiusConfiguration.nasId.source", r.NASID.Source,
				"DEVICE_MAC_ADDRESS", "DEVICE_NAME", "SITE_NAME", "BSSID")
		}
	}
	if f := b.ClientFilteringPolicy; f != nil {
		w.check("wifi.clientFilteringPolicy.action", f.Action, "ALLOW", "BLOCK")
		for i := range f.MACAddressFilter {
			if err := normalizeMACField("clientFilteringPolicy.macAddressFilter", &f.MACAddressFilter[i], true); err != nil {
				return err
			}
		}
	}
	if s := b.BlackoutScheduleConfiguration; s != nil {
		for _, d := range s.Days {
			w.check("wifi.blackoutSchedule.day", d.Day, "SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT")
		}
	}
	return nil
}

// iotFrequenciesGHz is the band of an IOT_OPTIMIZED broadcast. The contract does not declare
// broadcastingFrequenciesGHz for that type, and the UniFi Network UI fixes the band to 2.4 GHz.
// A value from the controller takes precedence.
var iotFrequenciesGHz = []float64{2.4}

func (b wifiWire) overview() WifiBroadcast {
	out := WifiBroadcast{
		ID: b.ID, Name: b.Name, Type: b.Type, Enabled: b.Enabled,
		SecurityType: b.SecurityConfiguration.Type, FrequenciesGHz: b.FrequenciesGHz,
	}
	if b.Type == "IOT_OPTIMIZED" && len(out.FrequenciesGHz) == 0 {
		out.FrequenciesGHz = append([]float64(nil), iotFrequenciesGHz...)
	}
	if b.Network != nil {
		out.NetworkType = b.Network.Type
		if b.Network.Type == "SPECIFIC" {
			out.NetworkID = b.Network.NetworkID
		}
	}
	if b.HotspotConfiguration != nil {
		out.HotspotType = b.HotspotConfiguration.Type
	}
	return out
}

// BasicDataRates is the basic data rate in kbit/s for each band.
type BasicDataRates struct {
	Band2GHz *int `json:"2.4,omitempty"`
	Band5GHz *int `json:"5,omitempty"`
}

// BlackoutDay is one day of a Wi-Fi blackout schedule.
type BlackoutDay struct {
	Day        string `json:"day"`
	Type       string `json:"type"`
	TimeRanges []struct {
		StartTime string `json:"startTime"`
		EndTime   string `json:"endTime"`
	} `json:"timeRanges,omitempty"`
}

// ClientFilter is the MAC address filter of a Wi-Fi broadcast.
type ClientFilter struct {
	Action       string   `json:"action"`
	MACAddresses []string `json:"macAddresses"`
}

// SAEConfiguration is the WPA3 SAE configuration.
type SAEConfiguration struct {
	AnticloggingThresholdSeconds int `json:"anticloggingThresholdSeconds"`
	SyncTimeSeconds              int `json:"syncTimeSeconds"`
}

// WifiSecurity holds the non-secret security settings of a Wi-Fi broadcast.
type WifiSecurity struct {
	PMFMode                   string            `json:"pmfMode,omitempty"`
	FastRoamingEnabled        *bool             `json:"fastRoamingEnabled,omitempty"`
	WPA3FastRoamingEnabled    *bool             `json:"wpa3FastRoamingEnabled,omitempty"`
	GroupRekeyIntervalSeconds *int              `json:"groupRekeyIntervalSeconds,omitempty"`
	SecurityMode              string            `json:"securityMode,omitempty"`
	SAEConfiguration          *SAEConfiguration `json:"saeConfiguration,omitempty"`
	Encryption                string            `json:"encryption,omitempty"`
	RadiusProfileID           string            `json:"radiusProfileId,omitempty"`
	RadiusNASIDType           string            `json:"radiusNasIdType,omitempty"`
	RadiusNASIDSource         string            `json:"radiusNasIdSource,omitempty"`
	RadiusNASIDValue          string            `json:"radiusNasIdValue,omitempty"`
	RadiusMACAddressFormat    string            `json:"radiusMacAddressFormat,omitempty"`
}

// WifiBroadcastDetail is one Wi-Fi broadcast with detail fields and no secrets.
type WifiBroadcastDetail struct {
	WifiBroadcast
	HideName                            *bool           `json:"hideName,omitempty"`
	ClientIsolationEnabled              *bool           `json:"clientIsolationEnabled,omitempty"`
	ClientFilter                        *ClientFilter   `json:"clientFilter,omitempty"`
	Security                            WifiSecurity    `json:"security"`
	BandSteeringEnabled                 *bool           `json:"bandSteeringEnabled,omitempty"`
	BSSTransitionEnabled                *bool           `json:"bssTransitionEnabled,omitempty"`
	MLOEnabled                          *bool           `json:"mloEnabled,omitempty"`
	ARPProxyEnabled                     *bool           `json:"arpProxyEnabled,omitempty"`
	AdvertiseDeviceName                 *bool           `json:"advertiseDeviceName,omitempty"`
	UAPSDEnabled                        *bool           `json:"uapsdEnabled,omitempty"`
	MulticastToUnicastConversionEnabled *bool           `json:"multicastToUnicastConversionEnabled,omitempty"`
	MulticastFilterAction               string          `json:"multicastFilterAction,omitempty"`
	MDNSProxyMode                       string          `json:"mdnsProxyMode,omitempty"`
	BasicDataRateKbps                   *BasicDataRates `json:"basicDataRateKbps,omitempty"`
	BlackoutSchedule                    []BlackoutDay   `json:"blackoutSchedule,omitempty"`
}

func (b wifiWire) detail() WifiBroadcastDetail {
	s := b.SecurityConfiguration
	out := WifiBroadcastDetail{
		WifiBroadcast:          b.overview(),
		HideName:               b.HideName,
		ClientIsolationEnabled: b.ClientIsolationEnabled,
		Security: WifiSecurity{
			PMFMode: s.PMFMode, FastRoamingEnabled: s.FastRoamingEnabled,
			WPA3FastRoamingEnabled: s.WPA3FastRoamingEnabled, GroupRekeyIntervalSeconds: s.GroupRekeyIntervalSeconds,
			SecurityMode: s.SecurityMode, Encryption: s.Encryption,
		},
		BandSteeringEnabled: b.BandSteeringEnabled, BSSTransitionEnabled: b.BSSTransitionEnabled,
		MLOEnabled: b.MLOEnabled, ARPProxyEnabled: b.ARPProxyEnabled,
		AdvertiseDeviceName: b.AdvertiseDeviceName, UAPSDEnabled: b.UAPSDEnabled,
		MulticastToUnicastConversionEnabled: b.MulticastToUnicastConversionEnabled,
		BasicDataRateKbps:                   b.BasicDataRateKbps,
	}
	if s.SAEConfiguration != nil {
		sae := SAEConfiguration(*s.SAEConfiguration)
		out.Security.SAEConfiguration = &sae
	}
	if r := s.RadiusConfiguration; r != nil {
		out.Security.RadiusProfileID, out.Security.RadiusNASIDType = r.ProfileID, r.NASID.Type
		switch r.NASID.Type {
		case "DERIVED":
			out.Security.RadiusNASIDSource = r.NASID.Source
		case "USER_DEFINED":
			out.Security.RadiusNASIDValue = r.NASID.Value
		}
		if r.MACAuthenticationConfiguration != nil {
			out.Security.RadiusMACAddressFormat = r.MACAuthenticationConfiguration.MACAddressFormat
		}
	}
	if f := b.ClientFilteringPolicy; f != nil {
		out.ClientFilter = &ClientFilter{Action: f.Action, MACAddresses: f.MACAddressFilter}
		if out.ClientFilter.MACAddresses == nil {
			out.ClientFilter.MACAddresses = []string{}
		}
	}
	if b.MulticastFilteringPolicy != nil {
		out.MulticastFilterAction = b.MulticastFilteringPolicy.Action
	}
	if b.MDNSProxyConfiguration != nil {
		out.MDNSProxyMode = b.MDNSProxyConfiguration.Mode
	}
	if b.BlackoutScheduleConfiguration != nil {
		out.BlackoutSchedule = b.BlackoutScheduleConfiguration.Days
	}
	return out
}

// ListWifiBroadcasts returns one page of Wi-Fi broadcasts.
func (c *Client) ListWifiBroadcasts(ctx context.Context, o ListOptions) (Page[WifiBroadcast], error) {
	return listPage[wifiWire](ctx, c, c.sitePath("wifi", "broadcasts"), o, wifiWire.overview)
}

// GetWifiBroadcast returns one Wi-Fi broadcast with detail fields. Passphrases and preshared keys
// are never decoded.
func (c *Client) GetWifiBroadcast(ctx context.Context, id string) (WifiBroadcastDetail, error) {
	var b wifiWire
	if err := c.get(ctx, c.sitePath("wifi", "broadcasts", id), nil, &b, false); err != nil {
		return WifiBroadcastDetail{}, err
	}
	return b.detail(), nil
}
