// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"os"
	"strings"
	"testing"
)

// TestLiveDiscovery is opt-in and makes only documented read-only requests.
// It reports outcomes without logging account identifiers or API responses.
func TestLiveDiscovery(t *testing.T) {
	if os.Getenv("ONEPROVIDER_VERIFY_DISCOVERY") != "1" {
		t.Skip("live discovery requires explicit sandbox authorization")
	}
	if os.Getenv("GITLAB_CI") == "true" &&
		(os.Getenv("CI_COMMIT_REF_PROTECTED") != "true" || os.Getenv("CI_ENVIRONMENT_NAME") != "onecloud-sandbox") {
		t.Fatal("live discovery is restricted to the protected OneCloud sandbox")
	}
	projectUUID := os.Getenv("ONEPROVIDER_SANDBOX_PROJECT_UUID")
	if !ValidUUID(projectUUID) {
		t.Fatal("set ONEPROVIDER_SANDBOX_PROJECT_UUID to the authorized project UUID")
	}
	client, err := New(os.Getenv("ONEPROVIDER_API_KEY"), os.Getenv("ONEPROVIDER_CLIENT_KEY"), nil)
	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	projects, err := client.ListProjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var selected *Project
	for _, project := range projects {
		if strings.EqualFold(project.UUID, projectUUID) {
			selected = &project
			break
		}
	}
	if selected == nil {
		t.Fatal("the authorized project was not present in OneCloud project discovery")
	}
	vms, err := client.ListVMs(ctx, projectUUID)
	if err != nil {
		t.Fatal(err)
	}
	if *selected.Instances != int64(len(vms)) {
		t.Fatal("project count differed from scoped inventory; check pagination or concurrent changes privately")
	}
	t.Logf("authorized project found; scoped VM count agrees (%d)", len(vms))

	locations, err := client.ListLocations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sizes, err := client.ListSizes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	templates, err := client.ListTemplates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("catalogs decoded: %d locations, %d sizes, %d templates", len(locations), len(sizes), len(templates))

	sizeIDs := make(map[DecimalID]struct{}, len(sizes))
	for _, size := range sizes {
		sizeIDs[size.ID] = struct{}{}
	}
	joined, unlisted := 0, 0
	for _, location := range locations {
		for _, id := range location.AvailableSizeIDs {
			if _, ok := sizeIDs[id]; ok {
				joined++
			} else {
				unlisted++
			}
		}
	}
	if joined == 0 {
		t.Fatal("no location availability entries joined to the size catalog")
	}
	t.Logf("location-to-size catalog links: %d matched, %d unlisted", joined, unlisted)
}
