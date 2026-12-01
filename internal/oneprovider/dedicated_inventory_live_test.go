// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"net/http"
	"os"
	"testing"
)

// TestLiveDedicatedInventory reports only contract outcomes. It never logs
// inventory, and only checks detail for an explicitly authorized server.
func TestLiveDedicatedInventory(t *testing.T) {
	if os.Getenv("ONEPROVIDER_VERIFY_DEDICATED_INVENTORY") != "1" {
		t.Skip("live dedicated inventory requires explicit sandbox authorization")
	}
	if os.Getenv("GITLAB_CI") == "true" &&
		(os.Getenv("CI_COMMIT_REF_PROTECTED") != "true" || os.Getenv("CI_ENVIRONMENT_NAME") != "onecloud-sandbox") {
		t.Fatal("live dedicated inventory is restricted to the protected sandbox")
	}
	target := os.Getenv("ONEPROVIDER_SANDBOX_SERVER_ID")
	if target != "" && !decimalPattern.MatchString(target) {
		t.Fatal("ONEPROVIDER_SANDBOX_SERVER_ID must be an exact decimal identifier")
	}
	client, err := New(os.Getenv("ONEPROVIDER_API_KEY"), os.Getenv("ONEPROVIDER_CLIENT_KEY"), nil)
	if err != nil {
		t.Fatal(err)
	}

	var list struct {
		Servers []struct {
			ID DecimalID `json:"server_id"`
		} `json:"servers"`
	}
	ctx := t.Context()
	if err := client.do(ctx, "list dedicated servers", http.MethodGet, "/server/list", nil, nil, &list); err != nil {
		t.Fatal(err)
	}
	if list.Servers == nil {
		t.Fatal("dedicated inventory did not include an explicit server list")
	}
	seen := make(map[DecimalID]struct{}, len(list.Servers))
	for _, server := range list.Servers {
		if server.ID == "" {
			t.Fatal("dedicated inventory contained a missing server ID")
		}
		if _, exists := seen[server.ID]; exists {
			t.Fatal("dedicated inventory contained a duplicate server ID")
		}
		seen[server.ID] = struct{}{}
	}
	if len(seen) == 0 {
		t.Log("dedicated inventory returned an explicit empty list")
	} else {
		t.Log("dedicated inventory returned a nonempty list with unique decimal IDs")
	}
	if target == "" {
		t.Log("dedicated detail was not requested; no authorized server ID was supplied")
		return
	}
	if _, exists := seen[DecimalID(target)]; !exists {
		t.Fatal("the authorized server was not in the account inventory")
	}
	var detail struct {
		ID DecimalID `json:"server_id"`
	}
	if err := client.do(ctx, "get dedicated server detail", http.MethodGet, "/server/info/"+target, nil, nil, &detail); err != nil {
		t.Fatal(err)
	}
	if string(detail.ID) != target {
		t.Fatal("dedicated detail did not return the exact listed server ID")
	}
	t.Log("dedicated list and detail matched the authorized server ID")
}
