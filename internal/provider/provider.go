// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var _ provider.Provider = (*oneProvider)(nil)

type oneProvider struct {
	version string
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &oneProvider{version: version}
	}
}

func (p *oneProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "oneprovider"
	resp.Version = p.version
}

func (p *oneProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Unofficial provider for OneProvider."}
}

func (*oneProvider) Configure(context.Context, provider.ConfigureRequest, *provider.ConfigureResponse) {
}

func (*oneProvider) Resources(context.Context) []func() resource.Resource {
	return nil
}

func (*oneProvider) DataSources(context.Context) []func() datasource.DataSource {
	return nil
}
