// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
)

func TestCredentialConfiguration(t *testing.T) {
	t.Setenv("ONEPROVIDER_API_KEY", "env-api")
	t.Setenv("ONEPROVIDER_CLIENT_KEY", "env-client")

	for _, tc := range []struct {
		name        string
		api, client any
		wantAPI     string
		wantClient  string
		wantError   bool
	}{
		{name: "environment", wantAPI: "env-api", wantClient: "env-client"},
		{name: "explicit", api: "alias-api", client: "alias-client", wantAPI: "alias-api", wantClient: "alias-client"},
		{name: "incomplete", api: "alias-api", wantError: true},
		{name: "empty explicit", api: "", client: "alias-client", wantAPI: "", wantClient: "alias-client", wantError: true},
		{name: "invalid explicit", api: "alias\napi", client: "alias-client", wantAPI: "alias\napi", wantClient: "alias-client", wantError: true},
		{name: "unknown explicit", api: tftypes.UnknownValue, client: "alias-client"},
		{name: "unknown incomplete", api: tftypes.UnknownValue, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := New("test")().(*oneProvider)
			called := false
			p.newClient = func(api, client string) (*oneprovider.Client, error) {
				called = true
				if api != tc.wantAPI || client != tc.wantClient {
					t.Error("incorrect credential source")
				}
				return oneprovider.New(api, client, nil)
			}
			ctx := t.Context()
			var schema provider.SchemaResponse
			p.Schema(ctx, provider.SchemaRequest{}, &schema)
			raw := tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), map[string]tftypes.Value{
				"api_key":    tftypes.NewValue(tftypes.String, tc.api),
				"client_key": tftypes.NewValue(tftypes.String, tc.client),
			})
			var resp provider.ConfigureResponse
			p.Configure(ctx, provider.ConfigureRequest{Config: tfsdk.Config{Schema: schema.Schema, Raw: raw}}, &resp)
			if resp.Diagnostics.HasError() != tc.wantError || called != (tc.wantClient != "") {
				t.Fatalf("unexpected configure result: diagnostics=%v client factory called=%t", resp.Diagnostics, called)
			}
			if !tc.wantError && called && (resp.ResourceData == nil || resp.ResourceData != resp.DataSourceData) {
				t.Fatal("configuration did not provide the same instance client to resources and data sources")
			}
		})
	}
}
