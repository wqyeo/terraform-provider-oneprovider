// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSSHKeyInventory(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload string
		wantID  string
		wantErr bool
	}{
		{"explicit empty", `{"keys":[]}`, "", false},
		{"opaque identifier", `{"keys":[{"uuid":"Key_123.ab","name":"example","value":"public material"}]}`, "Key_123.ab", false},
		{"missing inventory", `{}`, "", true},
		{"null inventory", `{"keys":null}`, "", true},
		{"wrong shape", `{"keys":{}}`, "", true},
		{"invalid identifier", `{"keys":[{"uuid":"../bad","name":"example"}]}`, "", true},
		{"duplicate identifier", `{"keys":[{"uuid":"key-1","name":"one"},{"uuid":"key-1","name":"two"}]}`, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := New("fake-api", "fake-client", transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.Path != "/vm/sshkeys/list" {
					t.Fatal("unexpected request")
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"result":"success","response":` + tc.payload + `}`)),
				}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			keys, err := client.ListSSHKeys(t.Context())
			if tc.wantErr {
				if err == nil || keys != nil {
					t.Fatalf("expected invalid inventory, got %v", err)
				}
				return
			}
			if err != nil || keys == nil || (tc.wantID == "" && len(keys) != 0) ||
				(tc.wantID != "" && (len(keys) != 1 || keys[0].ID != tc.wantID)) {
				t.Fatalf("unexpected valid inventory: %v", err)
			}
		})
	}
}
