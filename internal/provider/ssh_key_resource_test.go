// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/oneprovider"
	"golang.org/x/crypto/ssh"
)

func TestProtocolSSHKeyLifecycle(t *testing.T) {
	requireTerraform(t)
	const id, address = "Key_123.ab", "oneprovider_ssh_key.test"
	public := testSSHPublicKey(t)
	var mu sync.Mutex
	var current []oneprovider.SSHKey
	var previous []oneprovider.SSHKey
	var delay bool
	var writes []string
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if req.Method == http.MethodGet && req.URL.Path == "/vm/sshkeys/list" {
			rows := current
			if delay {
				rows = previous
				delay = false
			}
			if rows == nil {
				rows = []oneprovider.SSHKey{}
			}
			body, err := json.Marshal(rows)
			if err != nil {
				t.Error(err)
			}
			fmt.Fprintf(w, `{"result":"success","response":{"keys":%s}}`, body)
			return
		}
		if req.Method != http.MethodPost || req.ParseForm() != nil {
			t.Errorf("unexpected API request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writes = append(writes, req.URL.Path)
		previous = slices.Clone(current)
		switch req.URL.Path {
		case "/vm/sshkey/new":
			if len(current) != 0 || req.PostForm.Get("key_name") != "example-key" || req.PostForm.Get("key_value") != public {
				t.Error("unexpected account key create payload")
			}
			current = []oneprovider.SSHKey{{ID: id, Name: "example-key", PublicKey: public}}
			delay = true
		case "/vm/sshkey/edit":
			if len(current) != 1 || req.PostForm.Get("ssh_key") != id ||
				req.PostForm.Get("key_name") != "example-renamed" || req.PostForm.Get("key_value") != public {
				t.Error("unexpected account key rename payload")
			}
			current = []oneprovider.SSHKey{{ID: id, Name: "example-renamed", PublicKey: public}}
		case "/vm/sshkey/delete":
			if len(current) != 1 || req.PostForm.Get("ssh_key") != id || len(req.PostForm) != 1 {
				t.Error("unexpected account key delete payload")
			}
			current = nil
			delay = true
		default:
			t.Errorf("unexpected account key mutation %s", req.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"result":"success","response":{"message":"ok"}}`)
	})
	config := fmt.Sprintf(`
provider "oneprovider" {
  api_key    = "test-api"
  client_key = "test-client"
}
resource "oneprovider_ssh_key" "test" {
  name       = "example-key"
  public_key = %q
}
`, public)
	renamed := strings.Replace(config, `"example-key"`, `"example-renamed"`, 1)
	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: offlineProvider(t, handler),
		Steps: []resource.TestStep{
			{Config: config, Check: resource.TestCheckResourceAttr(address, "id", id)},
			{Config: renamed, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "id", id),
				resource.TestCheckResourceAttr(address, "name", "example-renamed"),
				resource.TestCheckResourceAttr(address, "public_key", public),
			)},
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
			{Config: renamed, PlanOnly: true},
		},
	})
	mu.Lock()
	defer mu.Unlock()
	if len(current) != 0 || !slices.Equal(writes, []string{"/vm/sshkey/new", "/vm/sshkey/edit", "/vm/sshkey/delete"}) {
		t.Fatalf("expected one create, rename, and destroy, got %v", writes)
	}
}

func TestProtocolSSHKeyCreateDoesNotAdoptAfterRejection(t *testing.T) {
	requireTerraform(t)
	public := testSSHPublicKey(t)
	config := fmt.Sprintf(`
provider "oneprovider" {
  api_key    = "test-api"
  client_key = "test-client"
}
resource "oneprovider_ssh_key" "test" {
  name       = "example-key"
  public_key = %q
}
`, public)

	var creates atomic.Int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/vm/sshkeys/list":
			if creates.Load() == 0 {
				fmt.Fprint(w, `{"result":"success","response":{"keys":[]}}`)
				return
			}
			// The account now has a matching key, but this create was rejected.
			fmt.Fprintf(w, `{"result":"success","response":{"keys":[{"uuid":"other-key","name":"example-key","value":%q}]}}`, public)
		case req.Method == http.MethodPost && req.URL.Path == "/vm/sshkey/new":
			creates.Add(1)
			fmt.Fprint(w, `{"result":"error","error":{"code":801,"message":"synthetic rejection"}}`)
		default:
			t.Errorf("unexpected request after a rejected create: %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: offlineProvider(t, handler),
		Steps: []resource.TestStep{{
			Config:      config,
			ExpectError: regexp.MustCompile("Account SSH key creation was not confirmed"),
		}},
	})
	if creates.Load() != 1 {
		t.Fatalf("expected exactly one create attempt, got %d", creates.Load())
	}
}

func testSSHPublicKey(t *testing.T) string {
	t.Helper()
	key, err := ssh.NewPublicKey(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)).Public())
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}
