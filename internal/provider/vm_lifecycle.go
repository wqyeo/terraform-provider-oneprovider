// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
	"golang.org/x/crypto/ssh"
)

const (
	vmCreateTimeout      = 10 * time.Minute
	vmChangeTimeout      = 3 * time.Minute
	readBackPollInterval = 3 * time.Second
)

var (
	errVMInstalling = errors.New("VM detail is still installing; wait for complete identity and provisioning data")
	errVMNotListed  = errors.New("the VM was not found in its scoped inventory; location and ownership could not be confirmed")
)

func (r *vmResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var planned managedVMModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, vmCreateTimeout)
	defer cancel()
	if err := r.checkCreate(ctx, planned); err != nil {
		resp.Diagnostics.AddError("OneCloud VM preflight failed", err.Error())
		return
	}
	vmID, err := r.client.CreateVM(ctx, oneprovider.VMCreateParams{
		ProjectUUID: planned.Project, Hostname: planned.Hostname, LocationID: planned.LocationID,
		SizeID: planned.SizeID, TemplateID: planned.TemplateID, SSHPublicKey: planned.SSHKey.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("OneCloud VM create was not confirmed",
			fmt.Sprintf("%v. Check scoped inventory in OnePanel for the planned hostname before applying again.", err))
		return
	}

	// A known ID must survive an incomplete create whenever Terraform can store
	// partial state. It is safer to reconcile this object than to submit again.
	planned.ID = types.StringValue(planned.Project + "/" + vmID)
	planned.VMID = types.StringValue(vmID)
	planned.Status = types.StringNull()
	planned.IPv4 = types.SetNull(types.StringType)
	planned.IPv6 = types.SetNull(types.StringType)
	observed, err := r.waitForVM(ctx, planned, true)
	if err != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, &planned)...)
		resp.Diagnostics.AddError("OneCloud VM create needs reconciliation",
			fmt.Sprintf("VM %s was accepted, but its planned configuration could not be confirmed: %v. Inspect it in OnePanel before applying again.", planned.ID.ValueString(), err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &observed)...)
}

func (r *vmResource) checkCreate(ctx context.Context, planned managedVMModel) error {
	if r.client == nil {
		return errors.New("both OneProvider keys must be known to create a VM")
	}
	if key := planned.SSHKey.ValueString(); key != "" {
		_, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(key))
		if err != nil || len(options) != 0 || len(strings.TrimSpace(string(rest))) != 0 {
			return errors.New("ssh_public_key must contain one existing SSH public key without authorized_keys options")
		}
	}
	if err := r.confirmProject(ctx, planned.Project); err != nil {
		return err
	}
	inventory, err := r.client.ListVMs(ctx, planned.Project)
	if err != nil {
		return err
	}
	for _, vm := range inventory {
		if strings.EqualFold(vm.Hostname, planned.Hostname) {
			return errors.New("a VM with the planned hostname already exists in this project; confirm ownership before importing")
		}
	}
	locations, err := r.client.ListLocations(ctx)
	if err != nil {
		return err
	}
	locationAvailable := slices.ContainsFunc(locations, func(location oneprovider.Location) bool {
		return string(location.ID) == planned.LocationID && slices.Contains(location.AvailableSizeIDs, oneprovider.DecimalID(planned.SizeID))
	})
	sizes, err := r.client.ListSizes(ctx)
	if err != nil {
		return err
	}
	sizeEnabled := slices.ContainsFunc(sizes, func(size oneprovider.Size) bool {
		return string(size.ID) == planned.SizeID && size.CreationAllowed == "1"
	})
	if !locationAvailable || !sizeEnabled {
		return errors.New("the selected size is not enabled for creation at the selected location")
	}
	templates, err := r.client.ListTemplates(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(templates, func(template oneprovider.Template) bool { return string(template.ID) == planned.TemplateID }) {
		return errors.New("the selected template is missing from the template catalog")
	}
	return nil
}

func (r *vmResource) confirmProject(ctx context.Context, project string) error {
	projects, err := r.client.ListProjects(ctx)
	if err != nil {
		return err
	}
	for _, candidate := range projects {
		if strings.EqualFold(candidate.UUID, project) {
			return nil
		}
	}
	return errors.New("the configured OneCloud project is not in the accessible project list")
}

func (r *vmResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var previous, planned managedVMModel
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !previous.validIdentity() || previous.Project != planned.Project || !sameVMSelectors(previous, planned) || !previous.SSHKey.Equal(planned.SSHKey) {
		resp.Diagnostics.AddError("Unsafe OneCloud VM update", "Only a hostname change is supported on a VM with a verified, unchanged scope and provisioning configuration.")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, vmChangeTimeout)
	defer cancel()
	vmID := previous.VMID.ValueString()
	planned.VMID, planned.ID = previous.VMID, previous.ID
	current, err := r.refresh(ctx, previous.Project, vmID)
	if err != nil || !sameVMSelectors(current, planned) {
		resp.Diagnostics.AddError("Unable to confirm the OneCloud VM before rename",
			fmt.Sprintf("Check the VM's project, location, size and template. Read result: %v", err))
		return
	}
	if current.Hostname == planned.Hostname {
		current.SSHKey = planned.SSHKey
		resp.Diagnostics.Append(resp.State.Set(ctx, &current)...)
		return
	}
	writeErr := r.client.SetVMHostname(ctx, vmID, planned.Hostname)
	observed, err := r.waitForVM(ctx, planned, false)
	if err != nil {
		resp.Diagnostics.AddError("OneCloud VM rename was not confirmed",
			fmt.Sprintf("Terraform retained the existing state. Check OnePanel before retrying. Write result: %v. Read result: %v.", writeErr, err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &observed)...)
}

func (r *vmResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var previous managedVMModel
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !previous.validIdentity() || r.client == nil {
		resp.Diagnostics.AddError("Unable to verify OneCloud VM scope", "Both credentials and the full stored VM identity are required before deleting.")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, vmChangeTimeout)
	defer cancel()
	vmID := previous.VMID.ValueString()
	detail, err := r.client.GetVM(ctx, previous.Project, vmID)
	if err != nil || detail.Installing {
		resp.Diagnostics.AddError("Unable to confirm the OneCloud VM before destroy",
			fmt.Sprintf("Terraform retained the resource. Confirm the VM and its project in OnePanel. Read result: %v", err))
		return
	}
	before, err := r.client.ListVMs(ctx, previous.Project)
	if err != nil || !slices.ContainsFunc(before, func(vm oneprovider.VM) bool { return string(vm.ID) == vmID }) {
		resp.Diagnostics.AddError("Unable to verify OneCloud VM membership before destroy",
			"Terraform retained the resource because the VM was not confirmed in the stored project's scoped inventory.")
		return
	}
	writeErr := r.client.DestroyVM(ctx, vmID)
	var apiErr *oneprovider.Error
	if errors.As(writeErr, &apiErr) && apiErr.Kind == oneprovider.OverageError {
		resp.Diagnostics.AddError("OneCloud bandwidth overage requires a decision",
			"No charge was approved. Terraform retained the resource; review the quote in OnePanel.")
		return
	}
	err = waitForCondition(ctx, func() (bool, error) {
		inventory, err := r.client.ListVMs(ctx, previous.Project)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(inventory, func(vm oneprovider.VM) bool { return string(vm.ID) == vmID }) {
			return false, nil
		}
		if err := r.confirmProject(ctx, previous.Project); err != nil {
			return false, err
		}
		_, err = r.client.GetVM(ctx, previous.Project, vmID)
		var missing *oneprovider.Error
		if errors.As(err, &missing) && missing.Kind == oneprovider.APIError && missing.Code == "810" {
			return true, nil
		}
		return false, err
	})
	if writeErr != nil || err != nil {
		resp.Diagnostics.AddError("OneCloud VM destroy was not confirmed",
			fmt.Sprintf("Terraform retained the resource. Verify cleanup in OnePanel before retrying. Write result: %v. Read result: %v.", writeErr, err))
	}
}

func sameVMSelectors(actual, planned managedVMModel) bool {
	return actual.LocationID == planned.LocationID && actual.SizeID == planned.SizeID && actual.TemplateID == planned.TemplateID
}

func (r *vmResource) waitForVM(ctx context.Context, planned managedVMModel, afterCreate bool) (managedVMModel, error) {
	var observed managedVMModel
	err := waitForCondition(ctx, func() (bool, error) {
		state, err := r.refresh(ctx, planned.Project, planned.VMID.ValueString())
		if err != nil {
			var apiErr *oneprovider.Error
			if errors.Is(err, errVMInstalling) || errors.Is(err, errVMNotListed) ||
				(afterCreate && errors.As(err, &apiErr) &&
					(apiErr.StatusCode == http.StatusNotFound || apiErr.Code == "810")) {
				return false, nil
			}
			return false, err
		}
		if !sameVMSelectors(state, planned) {
			return false, errors.New("the observed VM's provisioning selectors did not match the plan")
		}
		if state.Hostname != planned.Hostname {
			return false, nil
		}
		observed = state
		observed.SSHKey = planned.SSHKey
		return true, nil
	})
	return observed, err
}

func waitForCondition(ctx context.Context, check func() (bool, error)) error {
	for ctx.Err() == nil {
		if ready, err := check(); ready || err != nil {
			return err
		}
		select {
		case <-ctx.Done():
		case <-time.After(readBackPollInterval):
		}
	}
	return ctx.Err()
}
