// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestInventoryEmptyAndInvalid(t *testing.T) {
	const project = "00000000-0000-4000-8000-000000000001"
	const vm = `{"id":"9007199254740993","hostname":"vm.example.test","ip":"","location":"Example","location_id":"42"}`
	const row = `{"uuid":"` + project + `","name":"Example","is_default":0,"instances":0}`
	const virtual = `{"uuid":"synthetic-virtual-project","name":"Virtual Example","is_default":1,"instances":0}`
	for _, tc := range []struct {
		name, response string
		projects       bool
		status         int
		wantError      ErrorKind
	}{
		{name: "empty projects", response: `{"projects":[]}`, projects: true},
		{name: "virtual default only", response: `{"projects":[` + virtual + `]}`, projects: true},
		{name: "duplicate virtual default", response: `{"projects":[` + virtual + `,` + virtual + `]}`, projects: true, wantError: PayloadError},
		{name: "non-default without UUID", response: `{"projects":[` + strings.Replace(virtual, `"is_default":1`, `"is_default":0`, 1) + `]}`, projects: true, wantError: PayloadError},
		{name: "missing projects", response: `{}`, projects: true, wantError: PayloadError},
		{name: "null projects", response: `{"projects":null}`, projects: true, wantError: PayloadError},
		{name: "duplicate project", response: `{"projects":[` + row + `,` + row + `]}`, projects: true, wantError: PayloadError},
		{name: "missing project fields", response: `{"projects":[{"uuid":"` + project + `"}]}`, projects: true, wantError: PayloadError},
		{name: "empty scoped collection", response: `{"project_uuid":"` + project + `","instances":[]}`},
		{name: "missing instances", response: `{"project_uuid":"` + project + `"}`, wantError: PayloadError},
		{name: "wrong project", response: `{"project_uuid":"00000000-0000-4000-8000-000000000002","instances":[]}`, wantError: PayloadError},
		{name: "duplicate VM", response: `{"project_uuid":"` + project + `","instances":[` + vm + `,` + vm + `]}`, wantError: PayloadError},
		{name: "forbidden", response: `{}`, status: 403, wantError: StatusError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status := tc.status
			if status == 0 {
				status = 200
			}
			client, err := New("test-api", "test-client", transportFunc(func(req *http.Request) (*http.Response, error) {
				wantPath := "/vm/listing/" + project
				if tc.projects {
					wantPath = "/vm/project/list"
				}
				if req.URL.Path != wantPath {
					t.Errorf("unexpected path: %s", req.URL.Path)
				}
				body := fmt.Sprintf(`{"result":"success","response":%s}`, tc.response)
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			var empty bool
			if tc.projects {
				items, listErr := client.ListProjects(t.Context())
				err, empty = listErr, items != nil && len(items) == 0
			} else {
				items, listErr := client.ListVMs(t.Context(), project)
				err, empty = listErr, items != nil && len(items) == 0
			}
			if tc.wantError == "" {
				if err != nil || !empty {
					t.Fatalf("expected a present, empty collection; got %v", err)
				}
				return
			}
			var apiErr *Error
			if !errors.As(err, &apiErr) || apiErr.Kind != tc.wantError {
				t.Fatalf("expected %s, got %v", tc.wantError, err)
			}
		})
	}
}
