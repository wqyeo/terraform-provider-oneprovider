// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
)

var (
	_ resource.ResourceWithConfigure      = (*vmResource)(nil)
	_ resource.ResourceWithImportState    = (*vmResource)(nil)
	_ resource.ResourceWithModifyPlan     = (*vmResource)(nil)
	_ resource.ResourceWithValidateConfig = (*vmResource)(nil)
)

type vmResource struct {
	client *oneprovider.Client
}

type managedVMModel struct {
	ID         types.String `tfsdk:"id"`
	VMID       types.String `tfsdk:"vm_id"`
	Project    string       `tfsdk:"project_uuid"`
	Hostname   string       `tfsdk:"hostname"`
	LocationID string       `tfsdk:"location_id"`
	SizeID     string       `tfsdk:"size_id"`
	TemplateID string       `tfsdk:"template_id"`
	SSHKey     types.String `tfsdk:"ssh_public_key"`
	Status     types.String `tfsdk:"status"`
	IPv4       types.Set    `tfsdk:"ipv4_addresses"`
	IPv6       types.Set    `tfsdk:"ipv6_addresses"`
}

func newVMResource() resource.Resource { return &vmResource{} }

func (*vmResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}

func (*vmResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replacement := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "Manages a VM in an explicitly selected OneCloud project.",
		Attributes: map[string]schema.Attribute{
			"id":           schema.StringAttribute{Computed: true, Description: "Terraform identity in project_uuid/vm_id form."},
			"vm_id":        schema.StringAttribute{Computed: true, Description: "Decimal OneCloud VM ID."},
			"project_uuid": schema.StringAttribute{Required: true, Description: "OneCloud project UUID. Cannot be changed after creation."},
			"hostname":     schema.StringAttribute{Required: true, Description: "Hostname of the VM."},
			"location_id":  schema.StringAttribute{Required: true, PlanModifiers: replacement, Description: "Location ID. Changing it replaces the VM."},
			"size_id":      schema.StringAttribute{Required: true, PlanModifiers: replacement, Description: "Plan size ID. Changing it replaces the VM."},
			"template_id":  schema.StringAttribute{Required: true, PlanModifiers: replacement, Description: "OS template ID. Changing it replaces the VM."},
			"ssh_public_key": schema.StringAttribute{
				Optional: true, PlanModifiers: replacement, Description: "Existing SSH public key, passed at creation. Changing it replaces the VM. Import cannot recover this value.",
			},
			"status": schema.StringAttribute{Computed: true, Description: "Observed OneCloud status."},
			"ipv4_addresses": schema.SetAttribute{
				Computed: true, ElementType: types.StringType, Description: "Observed IPv4 addresses.",
			},
			"ipv6_addresses": schema.SetAttribute{
				Computed: true, ElementType: types.StringType, Description: "Observed IPv6 addresses.",
			},
		},
	}
}

func (r *vmResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = nil
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*oneprovider.Client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider configuration", "The resource did not receive a OneProvider client.")
		return
	}
	r.client = client
}

func (*vmResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var previous, planned types.String
	projectPath := path.Root("project_uuid")
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, projectPath, &previous)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, projectPath, &planned)...)
	if !resp.Diagnostics.HasError() && !planned.IsUnknown() && !planned.Equal(previous) {
		resp.Diagnostics.AddAttributeError(projectPath, "A OneCloud VM cannot change projects",
			"Use a separate resource for a new project, or reconcile externally moved VMs by importing the correct identity.")
	}
}

func (*vmResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	projectPath := path.Root("project_uuid")
	var project types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, projectPath, &project)...)
	if !resp.Diagnostics.HasError() && !project.IsNull() && !project.IsUnknown() && !oneprovider.ValidUUID(project.ValueString()) {
		resp.Diagnostics.AddAttributeError(projectPath, "Invalid OneCloud project UUID",
			"Specify a UUID in 8-4-4-4-12 hexadecimal form.")
	}
	for _, selector := range []string{"location_id", "size_id", "template_id"} {
		selectorPath := path.Root(selector)
		var value types.String
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, selectorPath, &value)...)
		if !value.IsNull() && !value.IsUnknown() && !isDecimalVMID(value.ValueString()) {
			resp.Diagnostics.AddAttributeError(selectorPath, "Invalid OneCloud selector", "Specify a decimal catalog ID.")
		}
	}
}

func parseVMIdentity(id string) (string, string, bool) {
	project, vmID, found := strings.Cut(id, "/")
	return project, vmID, found && oneprovider.ValidUUID(project) && isDecimalVMID(vmID)
}

func isDecimalVMID(id string) bool {
	return id != "" && !strings.ContainsFunc(id, func(r rune) bool {
		return r < '0' || r > '9'
	})
}

func (state managedVMModel) validIdentity() bool {
	project, vmID, valid := parseVMIdentity(state.ID.ValueString())
	return valid && project == state.Project && vmID == state.VMID.ValueString()
}

func (r *vmResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var previous managedVMModel
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !previous.validIdentity() {
		resp.Diagnostics.AddError("Inconsistent OneCloud VM identity", "The stored VM ID and project UUID do not match the Terraform identity.")
		return
	}
	state, err := r.refresh(ctx, previous.Project, previous.VMID.ValueString())
	if errors.Is(err, errVMInstalling) {
		resp.Diagnostics.AddWarning("OneCloud VM is still installing",
			"Terraform retained the last verified state. Apply operations still require a fresh scope check.")
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to refresh OneCloud VM", err.Error())
		return
	}
	state.SSHKey = previous.SSHKey
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *vmResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	project, vmID, valid := parseVMIdentity(req.ID)
	if !valid {
		resp.Diagnostics.AddError("Invalid OneCloud VM import ID", "Specify an ID in project_uuid/vm_id form.")
		return
	}
	state, err := r.refresh(ctx, project, vmID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to import OneCloud VM", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *vmResource) refresh(ctx context.Context, project, vmID string) (managedVMModel, error) {
	if r.client == nil {
		return managedVMModel{}, errors.New("both OneProvider keys must be known to read a VM")
	}
	detail, err := r.client.GetVM(ctx, project, vmID)
	if err != nil {
		return managedVMModel{}, err
	}
	if detail.Installing {
		return managedVMModel{}, errVMInstalling
	}
	inventory, err := r.client.ListVMs(ctx, project)
	if err != nil {
		return managedVMModel{}, err
	}
	var location string
	for _, item := range inventory {
		if string(item.ID) == vmID {
			location = item.LocationID
			break
		}
	}
	if location == "" {
		return managedVMModel{}, errVMNotListed
	}
	sizes, err := r.client.ListSizes(ctx)
	if err != nil {
		return managedVMModel{}, err
	}
	templates, err := r.client.ListTemplates(ctx)
	if err != nil {
		return managedVMModel{}, err
	}
	var matchingSizes, matchingTemplates []oneprovider.DecimalID
	for _, size := range sizes {
		if size.Name == detail.Plan {
			matchingSizes = append(matchingSizes, size.ID)
		}
	}
	for _, template := range templates {
		if template.Name == detail.Template {
			matchingTemplates = append(matchingTemplates, template.ID)
		}
	}
	if len(matchingSizes) != 1 || len(matchingTemplates) != 1 {
		return managedVMModel{}, errors.New("the VM's plan and template labels do not identify unique catalog entries")
	}
	state := managedVMModel{
		ID: types.StringValue(project + "/" + vmID), VMID: types.StringValue(vmID),
		Project: project, Hostname: detail.Hostname, Status: types.StringValue(detail.Status),
		LocationID: location, SizeID: string(matchingSizes[0]), TemplateID: string(matchingTemplates[0]),
	}
	var ipv4, ipv6 []attr.Value
	for _, address := range detail.Addresses {
		value := types.StringValue(address.String())
		if address.Is4() {
			ipv4 = append(ipv4, value)
		} else {
			ipv6 = append(ipv6, value)
		}
	}
	state.IPv4 = types.SetValueMust(types.StringType, ipv4)
	state.IPv6 = types.SetValueMust(types.StringType, ipv6)
	return state, nil
}
