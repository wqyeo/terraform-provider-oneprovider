// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"context"
	"encoding/json"
	"net/http"
)

type Location struct {
	ID               DecimalID   `json:"id"`
	City             string      `json:"city"`
	Country          string      `json:"country"`
	Region           string      `json:"region"`
	AvailableSizeIDs []DecimalID `json:"available_sizes"`
}

type Size struct {
	ID              DecimalID   `json:"id"`
	Name            string      `json:"name"`
	Type            string      `json:"type"`
	CreationAllowed json.Number `json:"creation_allowed"`
}

type Template struct {
	ID   DecimalID `json:"id"`
	Name string    `json:"name"`
}

func (c *Client) ListLocations(ctx context.Context) ([]Location, error) {
	const operation = "list OneCloud locations"
	var groups map[string][]Location
	if err := c.do(ctx, operation, http.MethodGet, "/vm/locations", nil, nil, &groups); err != nil {
		return nil, err
	}
	locations := []Location{}
	seen := make(map[string]struct{})
	for region, items := range groups {
		if region == "" || items == nil {
			return nil, invalidInventory(operation)
		}
		for _, item := range items {
			if item.ID == "" || item.City == "" || item.Country == "" ||
				item.Region == "" || !recordID(seen, string(item.ID)) {
				return nil, invalidInventory(operation)
			}
			locations = append(locations, item)
		}
	}
	return locations, nil
}

func (c *Client) ListSizes(ctx context.Context) ([]Size, error) {
	const operation = "list OneCloud sizes"
	var sizes []Size
	if err := c.do(ctx, operation, http.MethodGet, "/vm/sizes", nil, nil, &sizes); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(sizes))
	for _, item := range sizes {
		if item.ID == "" || item.Name == "" || item.Type == "" || !recordID(seen, string(item.ID)) {
			return nil, invalidInventory(operation)
		}
	}
	return sizes, nil
}

func (c *Client) ListTemplates(ctx context.Context) ([]Template, error) {
	const operation = "list OneCloud templates"
	var templates []Template
	if err := c.do(ctx, operation, http.MethodGet, "/vm/templates", nil, nil, &templates); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(templates))
	for _, item := range templates {
		if item.ID == "" || item.Name == "" || !recordID(seen, string(item.ID)) {
			return nil, invalidInventory(operation)
		}
	}
	return templates, nil
}
