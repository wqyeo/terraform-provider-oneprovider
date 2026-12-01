// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
)

var (
	_ resource.ResourceWithConfigure      = (*sshKeyResource)(nil)
	_ resource.ResourceWithImportState    = (*sshKeyResource)(nil)
	_ resource.ResourceWithValidateConfig = (*sshKeyResource)(nil)
)

const sshKeyChangeTimeout = 45 * time.Second

type sshKeyResource struct {
	client *oneprovider.Client
}

type sshKeyModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	PublicKey types.String `tfsdk:"public_key"`
}

func newSSHKeyResource() resource.Resource { return &sshKeyResource{} }

func (*sshKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssh_key"
}

func (*sshKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages one public SSH key in the configured OneCloud account. Keys are account-wide, not project-scoped. " +
			"This resource does not assign keys to guests. In sandbox acceptance, renaming and deleting the account key " +
			"did not revoke access to an existing VM. OneCloud accepted a new VM request with a deleted key identifier, " +
			"but the new guest did not accept that key. A successful VM create is not an SSH access check.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "Exact account key identifier (returned by OneCloud as uuid)."},
			"name": schema.StringAttribute{Required: true, Description: "Account key name. Renaming preserves the identifier and public key material."},
			"public_key": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description: "One OpenSSH public key. Never supply a private key. Changes to this value replace the account key. " +
					"For a no-op plan after import, use the public key text stored by OneCloud.",
			},
		},
	}
}

func (r *sshKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (*sshKeyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config sshKeyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !config.Name.IsNull() && !config.Name.IsUnknown() && !oneprovider.ValidSSHKeyName(config.Name.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid account SSH key name",
			"Use a nonempty printable name without leading or trailing whitespace.")
	}
	if !config.PublicKey.IsNull() && !config.PublicKey.IsUnknown() && oneprovider.SSHKeyFingerprint(config.PublicKey.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(path.Root("public_key"), "Invalid SSH public key",
			"Supply a single OpenSSH public key without authorized_keys options.")
	}
}

func (r *sshKeyResource) inventory(ctx context.Context) ([]oneprovider.SSHKey, error) {
	if r.client == nil {
		return nil, errors.New("both OneProvider keys must be known to read the account key list")
	}
	return r.client.ListSSHKeys(ctx)
}

func (r *sshKeyResource) lookup(ctx context.Context, id string) (oneprovider.SSHKey, error) {
	if !oneprovider.ValidSSHKeyID(id) {
		return oneprovider.SSHKey{}, errors.New("invalid account key identifier")
	}
	keys, err := r.inventory(ctx)
	if err != nil {
		return oneprovider.SSHKey{}, err
	}
	index := slices.IndexFunc(keys, func(key oneprovider.SSHKey) bool { return key.ID == id })
	if index < 0 {
		return oneprovider.SSHKey{}, nil
	}
	key := keys[index]
	if oneprovider.SSHKeyFingerprint(key.PublicKey) == "" {
		return oneprovider.SSHKey{}, errors.New("the account key list did not return a valid public key for the identifier")
	}
	return key, nil
}

func (state sshKeyModel) matches(key oneprovider.SSHKey) bool {
	return key.ID != "" && key.ID == state.ID.ValueString() &&
		oneprovider.SSHKeyFingerprint(key.PublicKey) == oneprovider.SSHKeyFingerprint(state.PublicKey.ValueString())
}

func (r *sshKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key, err := r.lookup(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read account SSH key", err.Error())
		return
	}
	if key.ID == "" {
		resp.State.RemoveResource(ctx)
		return
	}
	if !state.matches(key) {
		resp.Diagnostics.AddError("Account key material changed", "Terraform retained state. Check the account and the public key before reconciling or re-importing.")
		return
	}
	state.Name = types.StringValue(key.Name)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *sshKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	key, err := r.lookup(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to import account SSH key", err.Error())
		return
	}
	if key.ID == "" {
		resp.Diagnostics.AddError("Account SSH key not found", "Import requires the exact identifier from the configured account's key inventory.")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &sshKeyModel{
		ID: types.StringValue(key.ID), Name: types.StringValue(key.Name), PublicKey: types.StringValue(strings.TrimSpace(key.PublicKey)),
	})...)
}

func (r *sshKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan sshKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name, publicKey := plan.Name.ValueString(), plan.PublicKey.ValueString()
	fingerprint := oneprovider.SSHKeyFingerprint(publicKey)
	if !oneprovider.ValidSSHKeyName(name) || fingerprint == "" {
		resp.Diagnostics.AddError("Invalid account SSH key plan", "The planned name and public key must be known and valid before creating a key.")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, sshKeyChangeTimeout)
	defer cancel()
	keys, err := r.inventory(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to verify account key inventory", err.Error())
		return
	}
	known := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		known[key.ID] = struct{}{}
		observed := oneprovider.SSHKeyFingerprint(key.PublicKey)
		if observed == "" {
			resp.Diagnostics.AddError("Unable to check for duplicate SSH keys", "The account inventory did not return a usable public value for an existing key.")
			return
		}
		if key.Name == name || observed == fingerprint {
			resp.Diagnostics.AddError("Account SSH key already exists", "An existing key has the selected name or public value. Inspect and import it if it is the intended key.")
			return
		}
	}
	writeErr := r.client.CreateSSHKey(ctx, name, publicKey)
	var id string
	err = waitForCondition(ctx, func() (bool, error) {
		keys, err := r.inventory(ctx)
		if err != nil {
			return false, err
		}
		for _, key := range keys {
			observed := oneprovider.SSHKeyFingerprint(key.PublicKey)
			if key.Name != name && observed != fingerprint {
				continue
			}
			_, existed := known[key.ID]
			if existed || id != "" || key.Name != name || observed != fingerprint {
				return false, errors.New("the new inventory did not uniquely identify the requested key")
			}
			id = key.ID
		}
		return id != "", nil
	})
	if writeErr != nil || err != nil {
		resp.Diagnostics.AddError("Account SSH key creation was not confirmed",
			fmt.Sprintf("No create was repeated. Inspect the configured account and import the exact new key if it exists before applying again. Write: %v. Read-back: %v.", writeErr, err))
		return
	}
	plan.ID = types.StringValue(id)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sshKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, name := state.ID.ValueString(), plan.Name.ValueString()
	ctx, cancel := context.WithTimeout(ctx, sshKeyChangeTimeout)
	defer cancel()
	key, err := r.lookup(ctx, id)
	if err != nil || !state.matches(key) || !oneprovider.ValidSSHKeyName(name) || !state.PublicKey.Equal(plan.PublicKey) {
		resp.Diagnostics.AddError("Unable to verify the account SSH key before renaming", fmt.Sprintf("Terraform retained state. Read: %v.", err))
		return
	}
	if key.Name != name {
		writeErr := r.client.RenameSSHKey(ctx, key, name)
		err = waitForCondition(ctx, func() (bool, error) {
			current, err := r.lookup(ctx, id)
			if err != nil {
				return false, err
			}
			if !state.matches(current) {
				return false, errors.New("the selected key was absent or its public key material changed")
			}
			return current.Name == name, nil
		})
		if err != nil {
			resp.Diagnostics.AddError("Account SSH key rename was not confirmed",
				fmt.Sprintf("Terraform retained state. Write: %v. Read-back: %v.", writeErr, err))
			return
		}
	}
	plan.ID = state.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sshKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state sshKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()
	ctx, cancel := context.WithTimeout(ctx, sshKeyChangeTimeout)
	defer cancel()
	key, err := r.lookup(ctx, id)
	if err != nil || (key.ID != "" && !state.matches(key)) {
		resp.Diagnostics.AddError("Unable to verify the account SSH key before deletion", fmt.Sprintf("Terraform retained state. Read: %v.", err))
		return
	}
	if key.ID == "" {
		return
	}
	writeErr := r.client.DeleteSSHKey(ctx, id)
	err = waitForCondition(ctx, func() (bool, error) {
		current, err := r.lookup(ctx, id)
		if err != nil {
			return false, err
		}
		if current.ID != "" && !state.matches(current) {
			return false, errors.New("the selected identifier now refers to different public key material")
		}
		return current.ID == "", nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Account SSH key deletion was not confirmed",
			fmt.Sprintf("Terraform retained state. Write: %v. Read-back: %v.", writeErr, err))
	}
}
