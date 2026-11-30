// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestProtocolVMImportAndPlan(t *testing.T) {
	requireTerraform(t)
	const (
		project = "00000000-0000-4000-8000-000000000001"
		vmID    = "9007199254740993"
		address = "oneprovider_vm.adopted"
	)
	settings := `
provider "oneprovider" {
  api_key    = "test-api"
  client_key = "test-client"
}
`
	config := settings + `
resource "oneprovider_vm" "adopted" {
  project_uuid = "` + project + `"
  hostname     = "vm.example.test"
  location_id  = "42"
  size_id      = "44"
  template_id  = "812"
}
`
	checkAction := func(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, action)}}
	}
	resource.Test(t, resource.TestCase{
		IsUnitTest: true,
		ProtoV6ProviderFactories: offlineProvider(t, fixtureHandler(t, map[string]string{
			"/vm/info/" + vmID:       "vm-detail.json",
			"/vm/listing/" + project: "vms.json",
			"/vm/sizes":              "sizes.json",
			"/vm/templates":          "templates.json",
		})),
		Steps: []resource.TestStep{
			{
				Config: config + `
import {
  to = oneprovider_vm.adopted
  id = "` + project + `/` + vmID + `"
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "id", project+"/"+vmID),
					resource.TestCheckResourceAttr(address, "vm_id", vmID),
					resource.TestCheckResourceAttr(address, "size_id", "44"),
					resource.TestCheckResourceAttr(address, "template_id", "812"),
				),
			},
			{Config: config},
			{
				Config:           strings.Replace(config, `hostname     = "vm.example.test"`, `hostname     = "renamed.example.test"`, 1),
				ExpectError:      regexp.MustCompile("VM update is unavailable"),
				ConfigPlanChecks: checkAction(plancheck.ResourceActionUpdate),
			},
			{
				Config:           strings.Replace(config, `size_id      = "44"`, `size_id      = "45"`, 1),
				ExpectError:      regexp.MustCompile("VM delete is unavailable"),
				ConfigPlanChecks: checkAction(plancheck.ResourceActionDestroyBeforeCreate),
			},
			{
				Config:   strings.Replace(config, project, "00000000-0000-4000-8000-000000000002", 1),
				PlanOnly: true, ExpectError: regexp.MustCompile("A OneCloud VM cannot change projects"),
			},
			{
				Config: settings + `
removed {
  from = oneprovider_vm.adopted
  lifecycle {
    destroy = false
  }
}
`,
			},
		},
	})
}
