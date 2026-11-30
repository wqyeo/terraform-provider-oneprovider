// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
)

type locationModel struct {
	ID               string   `tfsdk:"id"`
	City             string   `tfsdk:"city"`
	Country          string   `tfsdk:"country"`
	Region           string   `tfsdk:"region"`
	AvailableSizeIDs []string `tfsdk:"available_size_ids"`
}

func newLocationsDataSource() datasource.DataSource {
	return &inventoryDataSource{
		suffix:      "vm_locations",
		description: "Lists OneCloud locations by location ID. Availability for a particular VM configuration must be checked separately.",
		result:      "locations",
		fields: map[string]schema.Attribute{
			"id":      schema.StringAttribute{Computed: true, Description: "Location ID."},
			"city":    schema.StringAttribute{Computed: true, Description: "City reported for this location."},
			"country": schema.StringAttribute{Computed: true, Description: "Country reported for this location."},
			"region":  schema.StringAttribute{Computed: true, Description: "Region reported for this location."},
			"available_size_ids": schema.SetAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Size IDs reported for this location. Check project and template compatibility separately.",
			},
		},
		load: func(ctx context.Context, client *oneprovider.Client, _ string) (any, error) {
			items, err := client.ListLocations(ctx)
			if err != nil {
				return nil, err
			}
			rows := make(map[string]locationModel, len(items))
			for _, item := range items {
				id := string(item.ID)
				var sizes []string
				if item.AvailableSizeIDs != nil {
					sizes = make([]string, 0, len(item.AvailableSizeIDs))
					for _, size := range item.AvailableSizeIDs {
						sizes = append(sizes, string(size))
					}
				}
				rows[id] = locationModel{id, item.City, item.Country, item.Region, sizes}
			}
			return rows, nil
		},
	}
}

type sizeModel struct {
	ID   string `tfsdk:"id"`
	Name string `tfsdk:"name"`
	Type string `tfsdk:"type"`
}

func newSizesDataSource() datasource.DataSource {
	return &inventoryDataSource{
		suffix:      "vm_sizes",
		description: "Lists OneCloud plan sizes by size ID. A listed size is not guaranteed to be available for a project or location.",
		result:      "sizes",
		fields: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "Size ID."},
			"name": schema.StringAttribute{Computed: true, Description: "Plan name."},
			"type": schema.StringAttribute{Computed: true, Description: "Plan type reported by OneCloud."},
		},
		load: func(ctx context.Context, client *oneprovider.Client, _ string) (any, error) {
			items, err := client.ListSizes(ctx)
			if err != nil {
				return nil, err
			}
			rows := make(map[string]sizeModel, len(items))
			for _, item := range items {
				id := string(item.ID)
				rows[id] = sizeModel{id, item.Name, item.Type}
			}
			return rows, nil
		},
	}
}

type templateModel struct {
	ID   string `tfsdk:"id"`
	Name string `tfsdk:"name"`
}

func newTemplatesDataSource() datasource.DataSource {
	return &inventoryDataSource{
		suffix:      "vm_templates",
		description: "Lists OneCloud operating system templates by template ID. Verify the selected template with the desired plan and location.",
		result:      "templates",
		fields: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "OS template ID."},
			"name": schema.StringAttribute{Computed: true, Description: "OS template name."},
		},
		load: func(ctx context.Context, client *oneprovider.Client, _ string) (any, error) {
			items, err := client.ListTemplates(ctx)
			if err != nil {
				return nil, err
			}
			rows := make(map[string]templateModel, len(items))
			for _, item := range items {
				id := string(item.ID)
				rows[id] = templateModel{id, item.Name}
			}
			return rows, nil
		},
	}
}
