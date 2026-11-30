// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestVMDetail(t *testing.T) {
	const id = "9007199254740993"
	const project = "00000000-0000-4000-8000-000000000001"
	const sentinel = "synthetic-unpersisted-detail-value"
	body, err := os.ReadFile("testdata/vm-detail.json")
	if err != nil {
		t.Fatal(err)
	}
	complete := string(body)
	for _, tc := range []struct {
		name, body string
		status     int
		installing bool
		wantError  ErrorKind
	}{
		{"complete", complete, 200, false, ""},
		{"installing", `{"result":"success","response":{"is_installing":1,"progress":"1","message":"Installing"}}`, 200, true, ""},
		{"wrong project", strings.Replace(complete, project, "00000000-0000-4000-8000-000000000002", 1), 200, false, ScopeError},
		{"wrong VM", strings.Replace(complete, id, "42", 1), 200, false, ScopeError},
		{"unknown installation status", `{"result":"success","response":{"is_installing":2}}`, 200, false, PayloadError},
		{"bad address", strings.Replace(complete, "192.0.2.10", "bad", 1), 200, false, PayloadError},
		{"ambiguous not found", `{"error":{"message":"` + sentinel + `"}}`, 404, false, StatusError},
		{"access denied", `{"error":{"message":"` + sentinel + `"}}`, 403, false, StatusError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := New("test-api", "test-client", transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.Path != "/vm/info/"+id {
					t.Error("unexpected VM detail request")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			detail, err := client.GetVM(t.Context(), project, id)
			if strings.Contains(fmt.Sprintf("%+v %v", detail, err), sentinel) {
				t.Fatal("VM detail or diagnostic retained the returned password")
			}
			if tc.wantError != "" {
				var apiErr *Error
				if !errors.As(err, &apiErr) || apiErr.Kind != tc.wantError || detail.ID != "" {
					t.Fatalf("expected %s without an identity, got %v", tc.wantError, err)
				}
				return
			}
			if err != nil || detail.Installing != tc.installing {
				t.Fatalf("unexpected VM detail result: %v", err)
			}
			if tc.installing {
				if detail.ID != "" || detail.ProjectUUID != "" {
					t.Fatal("transitional response reported an unverified identity")
				}
				return
			}
			if detail.ID != id || detail.ProjectUUID != project || len(detail.Addresses) != 2 {
				t.Fatal("complete VM detail lost identity or address data")
			}
		})
	}
}
