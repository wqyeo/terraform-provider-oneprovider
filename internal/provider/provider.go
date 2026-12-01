// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
)

var _ provider.Provider = (*oneProvider)(nil)

type oneProvider struct {
	version   string
	newClient func(string, string) (*oneprovider.Client, error)
}

type credentials struct {
	APIKey    types.String `tfsdk:"api_key"`
	ClientKey types.String `tfsdk:"client_key"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &oneProvider{
			version: version,
			newClient: func(apiKey, clientKey string) (*oneprovider.Client, error) {
				return oneprovider.New(apiKey, clientKey, nil)
			},
		}
	}
}

func (p *oneProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "oneprovider"
	resp.Version = p.version
}

func (p *oneProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Unofficial provider for OneProvider.",
		Attributes: map[string]schema.Attribute{
			"api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "OneProvider API key. Set together with client_key or omit both to use the environment.",
			},
			"client_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "OneProvider client key. Set together with api_key or omit both to use the environment.",
			},
		},
	}
}

func (p *oneProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config credentials
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.APIKey.IsNull() != config.ClientKey.IsNull() {
		resp.Diagnostics.AddError("Incomplete OneProvider credentials",
			"Configure api_key and client_key together, or omit both to use ONEPROVIDER_API_KEY and ONEPROVIDER_CLIENT_KEY.")
		return
	}
	if config.APIKey.IsUnknown() || config.ClientKey.IsUnknown() {
		// Apply can configure the provider again once the explicit values are known.
		return
	}

	apiKey, clientKey := config.APIKey.ValueString(), config.ClientKey.ValueString()
	if config.APIKey.IsNull() {
		apiKey = os.Getenv("ONEPROVIDER_API_KEY")
		clientKey = os.Getenv("ONEPROVIDER_CLIENT_KEY")
	}
	client, err := p.newClient(apiKey, clientKey)
	if err != nil {
		resp.Diagnostics.AddError("Invalid OneProvider credentials",
			"Supply a valid pair through api_key and client_key or ONEPROVIDER_API_KEY and ONEPROVIDER_CLIENT_KEY. Both keys must be non-empty and contain only printable ASCII without spaces.")
		return
	}
	resp.DataSourceData = client
	resp.ResourceData = client
}

func (*oneProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{newVMResource, newSSHKeyResource}
}

func (*oneProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		newProjectsDataSource,
		newVMsDataSource,
		newLocationsDataSource,
		newSizesDataSource,
		newTemplatesDataSource,
	}
}
