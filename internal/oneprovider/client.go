// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	apiURL           = "https://api.oneprovider.com"
	requestTimeout   = 30 * time.Second
	maxResponseBytes = 8 << 20
)

// Client holds the credentials for one provider instance and is safe for concurrent use.
type Client struct {
	apiKey    string
	clientKey string
	http      *http.Client
}

// New constructs a client without making any requests. A non-nil transport is
// used by offline tests; requests issued by Client always name the OneProvider host.
func New(apiKey, clientKey string, transport http.RoundTripper) (*Client, error) {
	if !validKey(apiKey) || !validKey(clientKey) {
		return nil, fmt.Errorf("both keys must be non-empty and contain only printable ASCII without spaces")
	}

	return &Client{
		apiKey:    apiKey,
		clientKey: clientKey,
		http: &http.Client{
			Transport: transport,
			Timeout:   requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func validKey(key string) bool {
	return key != "" && !strings.ContainsFunc(key, func(r rune) bool {
		return r <= ' ' || r > '~'
	})
}

type ErrorKind string

const (
	InputError     ErrorKind = "invalid request input"
	TransportError ErrorKind = "transport failure"
	StatusError    ErrorKind = "unexpected HTTP status"
	APIError       ErrorKind = "API rejected the request"
	PayloadError   ErrorKind = "invalid API response"
	ScopeError     ErrorKind = "API response did not match the requested identity"
	OverageError   ErrorKind = "bandwidth overage requires approval"
)

// Error intentionally excludes response text and underlying network errors,
// which may contain credentials, private inventory, or request URLs.
type Error struct {
	Operation  string
	Kind       ErrorKind
	StatusCode int
	Code       string
	cause      error
}

func (e *Error) Error() string {
	if e.StatusCode != 0 {
		return fmt.Sprintf("%s: %s (HTTP %d)", e.Operation, e.Kind, e.StatusCode)
	}
	return fmt.Sprintf("%s: %s", e.Operation, e.Kind)
}

func (e *Error) Unwrap() error { return e.cause }

type envelope struct {
	Result   string          `json:"result"`
	Response json.RawMessage `json:"response"`
	Error    json.RawMessage `json:"error"`
}

// do accepts a fixed operation label and a route whose dynamic segments have
// already been escaped. It retains only verified, non-secret error metadata.
func (c *Client) do(ctx context.Context, operation, method, route string, query, form url.Values, dst any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, apiURL+route, body)
	if err != nil {
		return &Error{Operation: operation, Kind: TransportError}
	}
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Api-Key", c.apiKey)
	req.Header.Set("Client-Key", c.clientKey)
	req.Header.Set("User-Agent", "terraform-provider-oneprovider")
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.GetBody = nil
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return &Error{Operation: operation, Kind: TransportError, cause: ctx.Err()}
	}
	defer resp.Body.Close()
	status := resp.StatusCode
	isProviderStatus := status >= 800 && status <= 899
	if status != http.StatusOK && !isProviderStatus {
		return &Error{Operation: operation, Kind: StatusError, StatusCode: status}
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return &Error{Operation: operation, Kind: TransportError, StatusCode: status, cause: ctx.Err()}
	}
	return decodeResponse(operation, status, raw, dst)
}

func decodeResponse(operation string, status int, raw []byte, dst any) error {
	var result envelope
	if len(raw) > maxResponseBytes || json.Unmarshal(raw, &result) != nil {
		return &Error{Operation: operation, Kind: PayloadError, StatusCode: status}
	}
	if status != http.StatusOK || (len(result.Error) != 0 && string(result.Error) != "null") {
		err := &Error{Operation: operation, Kind: APIError, StatusCode: status}
		var detail struct {
			Code json.Number `json:"code"`
		}
		if json.Unmarshal(result.Error, &detail) == nil && detail.Code == "810" {
			// Observed after VM destruction. Preserve only this allowlisted code;
			// it does not prove absence on its own.
			err.Code = string(detail.Code)
		}
		return err
	}
	if result.Result != "success" || len(result.Response) == 0 || string(result.Response) == "null" ||
		json.Unmarshal(result.Response, dst) != nil {
		return &Error{Operation: operation, Kind: PayloadError, StatusCode: status}
	}
	return nil
}
