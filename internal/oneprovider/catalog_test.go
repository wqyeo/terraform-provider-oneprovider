// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCatalogEmptyAndInvalid(t *testing.T) {
	const location = `{"id":"42","region":"Example","city":"City","country":"Country"}`
	const size = `{"id":"44","name":"Small","type":"Example"}`
	const template = `{"id":"812","name":"Linux"}`
	for _, tc := range []struct {
		name, endpoint, payload string
		valid                   bool
	}{
		{"no locations", "locations", `{}`, true},
		{"empty region", "locations", `{"Example":[]}`, true},
		{"null region", "locations", `{"Example":null}`, false},
		{"duplicate location across regions", "locations", `{"A":[` + location + `],"B":[` + location + `]}`, false},
		{"no sizes", "sizes", `[]`, true},
		{"fractional size id", "sizes", `[{"id":44.1,"name":"Small","type":"Example"}]`, false},
		{"duplicate size", "sizes", `[` + size + `,` + size + `]`, false},
		{"no templates", "templates", `[]`, true},
		{"missing template name", "templates", `[{"id":"812"}]`, false},
		{"duplicate template", "templates", `[` + template + `,` + template + `]`, false},
		{"unexpected paginated shape", "templates", `{"items":[],"next":"page-2"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := New("test-api", "test-client", transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path != "/vm/"+tc.endpoint || req.Method != http.MethodGet {
					t.Error("unexpected catalog request")
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"result":"success","response":` + tc.payload + `}`)),
				}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			var empty bool
			switch tc.endpoint {
			case "locations":
				items, listErr := client.ListLocations(t.Context())
				err, empty = listErr, items != nil && len(items) == 0
			case "sizes":
				items, listErr := client.ListSizes(t.Context())
				err, empty = listErr, items != nil && len(items) == 0
			case "templates":
				items, listErr := client.ListTemplates(t.Context())
				err, empty = listErr, items != nil && len(items) == 0
			}
			if tc.valid {
				if err != nil || !empty {
					t.Fatalf("expected a present, empty catalog; got %v", err)
				}
				return
			}
			var apiErr *Error
			if !errors.As(err, &apiErr) || apiErr.Kind != PayloadError {
				t.Fatalf("expected invalid API response, got %v", err)
			}
		})
	}
}

func TestDecimalID(t *testing.T) {
	const exact = "9007199254740993"
	for _, body := range []string{exact, `"` + exact + `"`} {
		var id DecimalID
		if err := json.Unmarshal([]byte(body), &id); err != nil || string(id) != exact {
			t.Fatalf("want exact identifier %q, got %q (%v)", exact, id, err)
		}
	}
	for _, body := range []string{`null`, `true`, `-44`, `4e1`, `"44.0"`, `""`} {
		var id DecimalID
		if err := json.Unmarshal([]byte(body), &id); err == nil {
			t.Fatalf("accepted invalid identifier shape %s", body)
		}
	}
}
