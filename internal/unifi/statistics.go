package unifi

import "context"

// DeviceStatistics is the latest statistics of one device (data-model.md § 2.3). Every field is
// optional. Pointers keep "not reported" apart from zero; absent values are omitted from output.
type DeviceStatistics struct {
	DeviceID             string            `json:"deviceId"`
	UptimeSec            *int64            `json:"uptimeSec,omitempty"`
	CPUUtilizationPct    *float64          `json:"cpuUtilizationPct,omitempty"`
	MemoryUtilizationPct *float64          `json:"memoryUtilizationPct,omitempty"`
	LoadAverage1Min      *float64          `json:"loadAverage1Min,omitempty"`
	LoadAverage5Min      *float64          `json:"loadAverage5Min,omitempty"`
	LoadAverage15Min     *float64          `json:"loadAverage15Min,omitempty"`
	LastHeartbeatAt      string            `json:"lastHeartbeatAt,omitempty"`
	NextHeartbeatAt      string            `json:"nextHeartbeatAt,omitempty"`
	UplinkTxRateBps      *int64            `json:"uplinkTxRateBps,omitempty"`
	UplinkRxRateBps      *int64            `json:"uplinkRxRateBps,omitempty"`
	Radios               []RadioStatistics `json:"radios,omitempty"`
}

// RadioStatistics is the latest statistics of one radio.
type RadioStatistics struct {
	FrequencyGHz float64  `json:"frequencyGHz"`
	TxRetriesPct *float64 `json:"txRetriesPct,omitempty"`
}

type statisticsWire struct {
	UptimeSec            *int64   `json:"uptimeSec"`
	CPUUtilizationPct    *float64 `json:"cpuUtilizationPct"`
	MemoryUtilizationPct *float64 `json:"memoryUtilizationPct"`
	LoadAverage1Min      *float64 `json:"loadAverage1Min"`
	LoadAverage5Min      *float64 `json:"loadAverage5Min"`
	LoadAverage15Min     *float64 `json:"loadAverage15Min"`
	LastHeartbeatAt      string   `json:"lastHeartbeatAt"`
	NextHeartbeatAt      string   `json:"nextHeartbeatAt"`
	Uplink               *struct {
		TxRateBps *int64 `json:"txRateBps"`
		RxRateBps *int64 `json:"rxRateBps"`
	} `json:"uplink"`
	Interfaces struct {
		Radios []RadioStatistics `json:"radios"`
	} `json:"interfaces"`
}

func (s *statisticsWire) validate(*enumWarner) error {
	if err := validateTime("lastHeartbeatAt", s.LastHeartbeatAt); err != nil {
		return err
	}
	return validateTime("nextHeartbeatAt", s.NextHeartbeatAt)
}

// GetDeviceStatistics returns the latest statistics of one device.
func (c *Client) GetDeviceStatistics(ctx context.Context, deviceID string) (DeviceStatistics, error) {
	var s statisticsWire
	if err := c.get(ctx, c.sitePath("devices", deviceID, "statistics", "latest"), nil, &s, false); err != nil {
		return DeviceStatistics{}, err
	}
	out := DeviceStatistics{
		DeviceID: deviceID, UptimeSec: s.UptimeSec, CPUUtilizationPct: s.CPUUtilizationPct,
		MemoryUtilizationPct: s.MemoryUtilizationPct, LoadAverage1Min: s.LoadAverage1Min,
		LoadAverage5Min: s.LoadAverage5Min, LoadAverage15Min: s.LoadAverage15Min,
		LastHeartbeatAt: s.LastHeartbeatAt, NextHeartbeatAt: s.NextHeartbeatAt, Radios: s.Interfaces.Radios,
	}
	if s.Uplink != nil {
		out.UplinkTxRateBps, out.UplinkRxRateBps = s.Uplink.TxRateBps, s.Uplink.RxRateBps
	}
	return out, nil
}
