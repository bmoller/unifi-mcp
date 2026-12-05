package tools

import (
	"context"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bmoller/unifi-mcp/internal/unifi"
)

// fanOutLimit is the largest number of controller requests that one tool sends at the same time
// (research.md R10).
const fanOutLimit = 4

// FirmwareUpdate is a device that has a firmware update available.
type FirmwareUpdate struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Model           string `json:"model"`
	FirmwareVersion string `json:"firmwareVersion,omitempty"`
}

// SiteSummary is the output of get_site_summary (data-model.md § 2.5).
type SiteSummary struct {
	SiteID                    string           `json:"siteId"`
	SiteName                  string           `json:"siteName"`
	ApplicationVersion        string           `json:"applicationVersion"`
	DevicesByState            map[string]int   `json:"devicesByState"`
	DevicesWithFirmwareUpdate []FirmwareUpdate `json:"devicesWithFirmwareUpdate"`
	WANs                      []unifi.WAN      `json:"wans"`
	ClientsByType             map[string]int64 `json:"clientsByType"`
}

// runLimited runs each job with at most limit jobs at the same time. It returns the first error
// and cancels the context of the remaining jobs.
func runLimited(ctx context.Context, limit int, jobs []func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sem := make(chan struct{}, limit)
	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
	)
	for _, job := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				once.Do(func() { firstErr = ctx.Err() })
				return
			}
			defer func() { <-sem }()
			if err := job(ctx); err != nil {
				once.Do(func() { firstErr = err; cancel() })
			}
		}()
	}
	wg.Wait()
	return firstErr
}

func registerSummary(s *mcp.Server, d *Deps) {
	addTool(s, "get_site_summary",
		"Get a summary of the configured site: Network application version, device count by state, "+
			"devices with a firmware update available, WAN interfaces, and active client count by type. "+
			"Does not change the network.",
		nil,
		func(ctx context.Context, _ struct{}) (SiteSummary, error) {
			out := SiteSummary{
				SiteID: d.Client.SiteID(), SiteName: d.SiteName,
				DevicesByState: map[string]int{}, DevicesWithFirmwareUpdate: []FirmwareUpdate{},
				ClientsByType: map[string]int64{},
			}
			var mu sync.Mutex
			jobs := []func(context.Context) error{
				func(ctx context.Context) error {
					info, err := d.Client.GetInfo(ctx)
					out.ApplicationVersion = info.ApplicationVersion
					return err
				},
				func(ctx context.Context) error {
					devices, _, err := d.Client.ScanDevices(ctx, "")
					for _, dev := range devices {
						out.DevicesByState[dev.State]++
						if dev.FirmwareUpdatable {
							out.DevicesWithFirmwareUpdate = append(out.DevicesWithFirmwareUpdate, FirmwareUpdate{
								ID: dev.ID, Name: dev.Name, Model: dev.Model, FirmwareVersion: dev.FirmwareVersion,
							})
						}
					}
					return err
				},
				func(ctx context.Context) error {
					wans, err := d.Client.ScanWANs(ctx)
					out.WANs = wans
					return err
				},
			}
			for _, t := range unifi.ClientTypes {
				jobs = append(jobs, func(ctx context.Context) error {
					n, err := d.Client.CountClientsByType(ctx, t)
					mu.Lock()
					out.ClientsByType[t] = n
					mu.Unlock()
					return err
				})
			}
			if err := runLimited(ctx, fanOutLimit, jobs); err != nil {
				return SiteSummary{}, err
			}
			if out.WANs == nil {
				out.WANs = []unifi.WAN{}
			}
			return out, nil
		})
}
