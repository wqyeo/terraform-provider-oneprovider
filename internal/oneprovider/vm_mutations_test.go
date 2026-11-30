// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDestroyRequiresAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		want           ErrorKind
	}{
		{"confirmed", `{"message":"Virtual server destroyed"}`, ""},
		{"overage", `{"message":"quote","bandwidthOverusageCost":"1.00"}`, OverageError},
		{"unknown success", `{"message":"pending"}`, PayloadError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client, err := New("test-api", "test-client", transportFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != http.MethodPost || req.URL.Path != "/vm/destroy" {
					t.Error("unexpected request")
				}
				if err := req.ParseForm(); err != nil || len(req.PostForm) != 1 || req.PostForm.Get("vm_id") != "123" {
					t.Error("destroy request included unexpected options")
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"result":"success","response":` + tc.response + `}`)),
				}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			err = client.DestroyVM(t.Context(), "123")
			var apiErr *Error
			if (tc.want == "" && err != nil) || (tc.want != "" && (!errors.As(err, &apiErr) || apiErr.Kind != tc.want)) {
				t.Fatalf("unexpected outcome: %v", err)
			}
			if calls != 1 {
				t.Fatalf("expected one destroy request, got %d", calls)
			}
		})
	}
}

func TestCreateReturnsAmbiguousFailureWithoutReplay(t *testing.T) {
	const project = "00000000-0000-4000-8000-000000000001"
	calls := 0
	client, err := New("test-api", "test-client", transportFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != http.MethodPost || req.URL.Path != "/vm/create" || req.GetBody != nil {
			t.Error("create used the wrong route or made the request replayable")
		}
		if err := req.ParseForm(); err != nil || req.PostForm.Get("project_uuid") != project ||
			req.PostForm.Get("sshKeySingleUse") != "synthetic public key" {
			t.Error("create form did not include the explicit project and public key")
		}
		return nil, errors.New("synthetic lost response")
	}))
	if err != nil {
		t.Fatal(err)
	}
	id, err := client.CreateVM(t.Context(), VMCreateParams{
		ProjectUUID: project, Hostname: "vm.example.test", LocationID: "42", SizeID: "44",
		TemplateID: "812", SSHPublicKey: "synthetic public key",
	})
	var apiErr *Error
	if id != "" || !errors.As(err, &apiErr) || apiErr.Kind != TransportError || calls != 1 {
		t.Fatalf("expected one uncertain create without an ID, got %d calls and %v", calls, err)
	}
}
