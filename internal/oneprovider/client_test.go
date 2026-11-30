// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRequest(t *testing.T) {
	const apiKey, clientKey = "test-api-key", "test-client-key"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.EscapedPath() != "/vm/example/a%2Fb/" ||
			req.URL.Query().Get("filter") != "a&b" {
			t.Error("unexpected request routing")
		}
		if req.Header.Get("Api-Key") != apiKey || req.Header.Get("Client-Key") != clientKey ||
			req.Header.Get("User-Agent") != "terraform-provider-oneprovider" {
			t.Error("unexpected request headers")
		}
		if err := req.ParseForm(); err != nil || req.PostForm.Get("hostname") != "host+name" {
			t.Error("unexpected form encoding")
		}
		fmt.Fprint(w, `{"result":"success","response":{"id":"12345"}}`)
	}))
	t.Cleanup(server.Close)

	client, err := New(apiKey, clientKey, transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" || req.URL.Host != "api.oneprovider.com" || req.GetBody != nil {
			t.Error("unexpected destination or replayable request body")
		}
		loopback, _ := url.Parse(server.URL)
		req = req.Clone(req.Context())
		req.URL.Host = loopback.Host
		return server.Client().Transport.RoundTrip(req)
	}))
	if err != nil {
		t.Fatal(err)
	}
	var output struct{ ID string }
	err = client.do(t.Context(), "test request", http.MethodPost, "/vm/example/"+url.PathEscape("a/b")+"/",
		url.Values{"filter": {"a&b"}}, url.Values{"hostname": {"host+name"}}, &output)
	if err != nil || output.ID != "12345" {
		t.Fatalf("request failed: %v", err)
	}
}

func TestResponseErrors(t *testing.T) {
	const sentinel = "never-print-test-sentinel"
	for _, tc := range []struct {
		name   string
		status int
		body   string
		kind   ErrorKind
	}{
		{"redirect", 302, "", StatusError},
		{"forbidden", 403, sentinel, StatusError},
		{"nonstandard", 811, `{"error":{"code":123,"message":"` + sentinel + `"}}`, APIError},
		{"error under 200", 200, `{"result":"success","response":{},"error":{"code":"` + sentinel + `"}}`, APIError},
		{"invalid envelope", 200, `{"result":"error","response":{}}`, PayloadError},
		{"missing payload", 200, `{"result":"success"}`, PayloadError},
		{"null payload", 200, `{"result":"success","response":null}`, PayloadError},
		{"wrong payload type", 200, `{"result":"success","response":[]}`, PayloadError},
		{"html", 200, "<html>" + sentinel + "</html>", PayloadError},
		{"oversized body", 200, strings.Repeat(" ", maxResponseBytes+1), PayloadError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := New(sentinel, sentinel, transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "api.oneprovider.com" {
					t.Fatal("request followed a redirect")
				}
				return &http.Response{
					StatusCode: tc.status,
					Body:       io.NopCloser(strings.NewReader(tc.body)),
					Header:     http.Header{"Location": {"https://example.test/" + sentinel}},
				}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			var apiErr *Error
			var output struct{}
			err = client.do(t.Context(), "test response", http.MethodGet, "/vm/project/list", nil, nil, &output)
			if !errors.As(err, &apiErr) || apiErr.Kind != tc.kind || apiErr.StatusCode != tc.status {
				t.Fatalf("expected %s (HTTP %d), got %v", tc.kind, tc.status, err)
			}
			if strings.Contains(err.Error(), sentinel) {
				t.Fatal("error exposed sensitive data")
			}
		})
	}
}

func TestTransportCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client, err := New("api", "client", transportFunc(func(req *http.Request) (*http.Response, error) {
		cancel()
		<-req.Context().Done()
		return nil, errors.New("private network data")
	}))
	if err != nil {
		t.Fatal(err)
	}
	err = client.do(ctx, "test cancellation", http.MethodGet, "/vm/project/list", nil, nil, nil)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Kind != TransportError || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if strings.Contains(err.Error(), "private network data") {
		t.Fatal("error exposed underlying transport details")
	}
}

func FuzzResponseEnvelope(f *testing.F) {
	f.Add([]byte(`{"result":"success","response":{"id":"9007199254740993"}}`))
	f.Add([]byte(`{"error":{"code":123,"message":"arbitrary API text"}}`))
	f.Add([]byte(`{"result":"success","response":null}`))
	f.Add([]byte(`<html>arbitrary response</html>`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		var output struct{ ID string }
		err := decodeResponse("fuzz response", http.StatusOK, raw, &output)
		if err == nil {
			return
		}
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusOK ||
			(apiErr.Kind != APIError && apiErr.Kind != PayloadError) {
			t.Fatal("unexpected protocol error type")
		}
		want := fmt.Sprintf("fuzz response: %s (HTTP 200)", apiErr.Kind)
		if err.Error() != want {
			t.Fatal("response diagnostic included unexpected content")
		}
	})
}
