// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
)

var (
	_ datasource.DataSourceWithConfigure      = (*inventoryDataSource)(nil)
	_ datasource.DataSourceWithValidateConfig = (*inventoryDataSource)(nil)
)

type inventoryDataSource struct {
	suffix        string
	description   string
	result        string
	fields        map[string]schema.Attribute
	projectScoped bool
	load          func(context.Context, *oneprovider.Client, string) (any, error)
	client        *oneprovider.Client
}

func (d *inventoryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.suffix
}

func (d *inventoryDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: d.description,
		Attributes: map[string]schema.Attribute{
			d.result: schema.MapNestedAttribute{
				Computed:     true,
				NestedObject: schema.NestedAttributeObject{Attributes: d.fields},
			},
		},
	}
	if d.projectScoped {
		resp.Schema.Attributes["project_uuid"] = schema.StringAttribute{
			Required:    true,
			Description: "UUID of the OneCloud project to list. Obtain it from oneprovider_vm_projects.",
		}
	}
}

func (d *inventoryDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = nil
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*oneprovider.Client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider configuration", "The data source did not receive a OneProvider client.")
		return
	}
	d.client = client
}

func (d *inventoryDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	if !d.projectScoped {
		return
	}
	var project types.String
	projectPath := path.Root("project_uuid")
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, projectPath, &project)...)
	if !resp.Diagnostics.HasError() && !project.IsUnknown() && !project.IsNull() &&
		!oneprovider.ValidUUID(project.ValueString()) {
		resp.Diagnostics.AddAttributeError(projectPath, "Invalid OneCloud project UUID",
			"Specify a UUID in 8-4-4-4-12 hexadecimal form.")
	}
}

func (d *inventoryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.client == nil {
		resp.Diagnostics.AddError("OneProvider credentials are unavailable", "Both keys must be known before reading inventory.")
		return
	}
	var project types.String
	if d.projectScoped {
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("project_uuid"), &project)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	rows, err := d.load(ctx, d.client, project.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read OneCloud inventory", err.Error())
		return
	}
	fieldTypes := make(map[string]attr.Type, len(d.fields))
	for name, field := range d.fields {
		fieldTypes[name] = field.GetType()
	}
	result, diags := types.MapValueFrom(ctx, types.ObjectType{AttrTypes: fieldTypes}, rows)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if d.projectScoped {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_uuid"), project)...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(d.result), result)...)
}

type projectModel struct {
	UUID      string `tfsdk:"uuid"`
	Name      string `tfsdk:"name"`
	IsDefault bool   `tfsdk:"is_default"`
	Instances int64  `tfsdk:"instances"`
}

func newProjectsDataSource() datasource.DataSource {
	return &inventoryDataSource{
		suffix:      "vm_projects",
		description: "Lists accessible OneCloud projects by project UUID.",
		result:      "projects",
		fields: map[string]schema.Attribute{
			"uuid":       schema.StringAttribute{Computed: true, Description: "Project UUID."},
			"name":       schema.StringAttribute{Computed: true, Description: "Project name."},
			"is_default": schema.BoolAttribute{Computed: true, Description: "Whether this is the account's default OneCloud project."},
			"instances":  schema.Int64Attribute{Computed: true, Description: "VM count reported for the project."},
		},
		load: func(ctx context.Context, client *oneprovider.Client, _ string) (any, error) {
			items, err := client.ListProjects(ctx)
			if err != nil {
				return nil, err
			}
			rows := make(map[string]projectModel, len(items))
			for _, item := range items {
				rows[item.UUID] = projectModel{item.UUID, item.Name, *item.IsDefault == 1, *item.Instances}
			}
			return rows, nil
		},
	}
}

type vmModel struct {
	ID         string `tfsdk:"id"`
	Hostname   string `tfsdk:"hostname"`
	IP         string `tfsdk:"ip"`
	Location   string `tfsdk:"location"`
	LocationID string `tfsdk:"location_id"`
}

func newVMsDataSource() datasource.DataSource {
	return &inventoryDataSource{
		suffix:        "vms",
		description:   "Lists VM summaries for one explicitly selected OneCloud project, by VM ID.",
		result:        "vms",
		projectScoped: true,
		fields: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Computed: true, Description: "VM ID."},
			"hostname":    schema.StringAttribute{Computed: true, Description: "Hostname reported in the scoped inventory."},
			"ip":          schema.StringAttribute{Computed: true, Description: "IP address reported in the scoped inventory."},
			"location":    schema.StringAttribute{Computed: true, Description: "Location name."},
			"location_id": schema.StringAttribute{Computed: true, Description: "Location ID."},
		},
		load: func(ctx context.Context, client *oneprovider.Client, project string) (any, error) {
			items, err := client.ListVMs(ctx, project)
			if err != nil {
				return nil, err
			}
			rows := make(map[string]vmModel, len(items))
			for _, item := range items {
				id := string(item.ID)
				rows[id] = vmModel{id, item.Hostname, *item.IP, item.Location, item.LocationID}
			}
			return rows, nil
		},
	}
}
