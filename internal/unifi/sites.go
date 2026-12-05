package unifi

import (
	"context"
	"errors"
)

// Info is the controller application information.
type Info struct {
	ApplicationVersion string `json:"applicationVersion"`
}

func (i *Info) validate(*enumWarner) error {
	if i.ApplicationVersion == "" {
		return errors.New("applicationVersion is missing")
	}
	return nil
}

// Site is a UniFi site.
type Site struct {
	ID                string `json:"id"`
	InternalReference string `json:"internalReference"`
	Name              string `json:"name"`
}

func (s *Site) validate(*enumWarner) error {
	if err := validateUUID("id", s.ID); err != nil {
		return err
	}
	if err := validateRequired("internalReference", s.InternalReference); err != nil {
		return err
	}
	return validateRequired("name", s.Name)
}

// GetInfo returns the controller application information.
func (c *Client) GetInfo(ctx context.Context) (Info, error) {
	var info Info
	err := c.get(ctx, "/v1/info", nil, &info, false)
	return info, err
}

// ListSites returns all sites, up to ScanLimit.
func (c *Client) ListSites(ctx context.Context) ([]Site, error) {
	sites, _, err := scanAll[Site](ctx, c, "/v1/sites", "", identity[Site])
	return sites, err
}
