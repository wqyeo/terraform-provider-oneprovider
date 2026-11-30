// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
)

type loopbackTransport struct {
	server *httptest.Server
	target *url.URL
}

func (tr loopbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "api.oneprovider.com" {
		return nil, errors.New("unexpected fake API request destination")
	}
	req = req.Clone(req.Context())
	req.URL.Host = tr.target.Host
	return tr.server.Client().Transport.RoundTrip(req)
}

func requireTerraform(t *testing.T) {
	t.Helper()
	if os.Getenv("TF_ACC_TERRAFORM_PATH") == "" {
		path, err := exec.LookPath("terraform")
		if err != nil {
			t.Skip("Terraform CLI is required for offline protocol tests")
		}
		t.Setenv("TF_ACC_TERRAFORM_PATH", path)
	}
}

func offlineProvider(t *testing.T, handler http.Handler) map[string]func() (tfprotov6.ProviderServer, error) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]func() (tfprotov6.ProviderServer, error){
		"oneprovider": func() (tfprotov6.ProviderServer, error) {
			p := New("test")().(*oneProvider)
			p.newClient = func(api, client string) (*oneprovider.Client, error) {
				return oneprovider.New(api, client, loopbackTransport{server, target})
			}
			return providerserver.NewProtocol6(p)(), nil
		},
	}
}

func fixtureHandler(t *testing.T, fixtures map[string]string) http.HandlerFunc {
	t.Helper()
	bodies := make(map[string][]byte, len(fixtures))
	for route, file := range fixtures {
		body, err := os.ReadFile("../oneprovider/testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		bodies[route] = body
	}
	return func(w http.ResponseWriter, req *http.Request) {
		body, ok := bodies[req.URL.Path]
		if req.Method != http.MethodGet || !ok {
			t.Errorf("unexpected API request: %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if req.Header.Get("Api-Key") != "test-api" || req.Header.Get("Client-Key") != "test-client" {
			t.Error("unexpected credentials sent to fake API")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}
}

func TestProtocolScopedInventory(t *testing.T) {
	requireTerraform(t)
	const project = "00000000-0000-4000-8000-000000000001"
	resource.Test(t, resource.TestCase{
		IsUnitTest: true,
		ProtoV6ProviderFactories: offlineProvider(t, fixtureHandler(t, map[string]string{
			"/vm/project/list":       "projects.json",
			"/vm/listing/" + project: "vms.json",
		})),
		Steps: []resource.TestStep{{
			Config: `
provider "oneprovider" {
  api_key    = "test-api"
  client_key = "test-client"
}
data "oneprovider_vm_projects" "available" {}
data "oneprovider_vms" "scoped" {
  project_uuid = one(keys(data.oneprovider_vm_projects.available.projects))
}`,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("data.oneprovider_vm_projects.available", "projects."+project+".uuid", project),
				resource.TestCheckResourceAttr("data.oneprovider_vms.scoped", "project_uuid", project),
				resource.TestCheckResourceAttr("data.oneprovider_vms.scoped", "vms.9007199254740993.id", "9007199254740993"),
				resource.TestCheckResourceAttr("data.oneprovider_vms.scoped", "vms.9007199254740993.location_id", "42"),
			),
		}},
	})
}

func TestProtocolProvisioningCatalog(t *testing.T) {
	requireTerraform(t)
	resource.Test(t, resource.TestCase{
		IsUnitTest: true,
		ProtoV6ProviderFactories: offlineProvider(t, fixtureHandler(t, map[string]string{
			"/vm/locations": "locations.json",
			"/vm/sizes":     "sizes.json",
			"/vm/templates": "templates.json",
		})),
		Steps: []resource.TestStep{{
			Config: `
provider "oneprovider" {
  api_key    = "test-api"
  client_key = "test-client"
}
data "oneprovider_vm_locations" "available" {}
data "oneprovider_vm_sizes" "available" {}
data "oneprovider_vm_templates" "available" {}
`,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("data.oneprovider_vm_locations.available", "locations.42.city", "Example City"),
				resource.TestCheckTypeSetElemAttr("data.oneprovider_vm_locations.available", "locations.42.available_size_ids.*", "44"),
				resource.TestCheckResourceAttr("data.oneprovider_vm_sizes.available", "sizes.44.name", "Example Small"),
				resource.TestCheckResourceAttr("data.oneprovider_vm_templates.available", "templates.812.name", "Example Linux"),
			),
		}},
	})
}
