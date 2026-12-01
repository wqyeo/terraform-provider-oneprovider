// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestProtocolVMLifecycle(t *testing.T) {
	requireTerraform(t)
	const (
		project = "00000000-0000-4000-8000-000000000001"
		vmID    = "9007199254740993"
		address = "oneprovider_vm.created"
	)
	fixtures := fixtureHandler(t, map[string]string{
		"/vm/project/list": "projects.json",
		"/vm/locations":    "locations.json",
		"/vm/sizes":        "sizes.json",
		"/vm/templates":    "templates.json",
	})
	detail, err := os.ReadFile("../oneprovider/testdata/vm-detail.json")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var hostname string
	var mutations []string
	var quoteOverage atomic.Bool
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/vm/listing/"+project:
			items := "[]"
			if hostname != "" {
				items = fmt.Sprintf(`[{"id":%s,"hostname":%q,"ip":"192.0.2.10","location":"Example City","location_id":"42"}]`, vmID, hostname)
			}
			fmt.Fprintf(w, `{"result":"success","response":{"project_uuid":%q,"instances":%s}}`, project, items)
		case req.Method == http.MethodGet && req.URL.Path == "/vm/info/"+vmID:
			if hostname == "" {
				fmt.Fprint(w, `{"result":"error","error":{"code":810,"message":"synthetic error"}}`)
				return
			}
			fmt.Fprint(w, strings.Replace(string(detail), "vm.example.test", hostname, 1))
		case req.Method == http.MethodPost:
			if err := req.ParseForm(); err != nil {
				t.Error("invalid form")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mutations = append(mutations, req.URL.Path)
			switch req.URL.Path {
			case "/vm/create":
				if hostname != "" || req.PostForm.Get("project_uuid") != project || req.PostForm.Get("instance_size") != "44" ||
					req.PostForm.Get("location_id") != "42" || req.PostForm.Get("template") != "812" {
					t.Error("create did not use the selected scope and catalog identifiers")
				}
				hostname = req.PostForm.Get("hostname")
				fmt.Fprintf(w, `{"result":"success","response":{"id":%s,"password":"synthetic-create-password"}}`, vmID)
			case "/vm/hostname":
				if hostname == "" || req.PostForm.Get("vm_id") != vmID {
					t.Error("rename targeted an unexpected VM")
				}
				hostname = req.PostForm.Get("hostname")
				fmt.Fprint(w, `{"result":"success","response":{"message":"hostname updated"}}`)
			case "/vm/destroy":
				if hostname == "" || req.PostForm.Get("vm_id") != vmID || len(req.PostForm) != 1 {
					t.Error("destroy targeted an unexpected VM or added unapproved options")
				}
				if quoteOverage.Load() {
					fmt.Fprint(w, `{"result":"success","response":{"message":"quote","bandwidthOverusageCost":"1.00"}}`)
					return
				}
				hostname = ""
				fmt.Fprint(w, `{"result":"success","response":{"message":"Virtual server destroyed"}}`)
			default:
				t.Errorf("unexpected mutation %s", req.URL.Path)
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			fixtures.ServeHTTP(w, req)
		}
	})

	config := `
provider "oneprovider" {
  api_key    = "test-api"
  client_key = "test-client"
}
resource "oneprovider_vm" "created" {
  project_uuid = "` + project + `"
  hostname     = "vm.example.test"
  location_id  = "42"
  size_id      = "44"
  template_id  = "812"
}
`
	renamedConfig := strings.Replace(config, "vm.example.test", "renamed.example.test", 1)
	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: offlineProvider(t, handler),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "id", project+"/"+vmID),
					func(state *terraform.State) error {
						vm := state.RootModule().Resources[address]
						for _, value := range vm.Primary.Attributes {
							if strings.Contains(value, "synthetic-create-password") ||
								strings.Contains(value, "synthetic-unpersisted-detail-value") {
								return fmt.Errorf("returned guest password was retained in state")
							}
						}
						return nil
					},
				),
			},
			{
				Config: renamedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr(address, "hostname", "renamed.example.test"),
			},
			{
				PreConfig:   func() { quoteOverage.Store(true) },
				Config:      renamedConfig,
				Destroy:     true,
				ExpectError: regexp.MustCompile("OneCloud bandwidth overage requires a decision"),
			},
			{
				PreConfig: func() { quoteOverage.Store(false) },
				Config:    renamedConfig,
				Check:     resource.TestCheckResourceAttr(address, "id", project+"/"+vmID),
			},
		},
	})
	mu.Lock()
	defer mu.Unlock()
	if hostname != "" || !slices.Equal(mutations, []string{"/vm/create", "/vm/hostname", "/vm/destroy", "/vm/destroy"}) {
		t.Fatalf("expected one create, one rename, and one request for each destroy operation; calls: %v", mutations)
	}
}

func TestWaitForConditionStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	err := waitForCondition(ctx, func() (bool, error) {
		cancel()
		return false, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
