// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

type VMCreateParams struct {
	ProjectUUID  string
	Hostname     string
	LocationID   string
	SizeID       string
	TemplateID   string
	SSHPublicKey string
}

// CreateVM submits one request. Lack of an ID on error is not proof that
// creation failed; the caller must not replay an ambiguous write.
func (c *Client) CreateVM(ctx context.Context, params VMCreateParams) (string, error) {
	const operation = "create OneCloud VM"
	if !ValidUUID(params.ProjectUUID) || !decimalPattern.MatchString(params.LocationID) ||
		!decimalPattern.MatchString(params.SizeID) || !decimalPattern.MatchString(params.TemplateID) ||
		strings.TrimSpace(params.Hostname) == "" {
		return "", &Error{Operation: operation, Kind: InputError}
	}
	form := url.Values{
		"project_uuid":  {params.ProjectUUID},
		"hostname":      {params.Hostname},
		"location_id":   {params.LocationID},
		"instance_size": {params.SizeID},
		"template":      {params.TemplateID},
	}
	if params.SSHPublicKey != "" {
		form.Set("sshKeySingleUse", strings.TrimSpace(params.SSHPublicKey))
	}
	var created struct {
		ID DecimalID `json:"id"`
	}
	if err := c.do(ctx, operation, http.MethodPost, "/vm/create", nil, form, &created); err != nil {
		return "", err
	}
	if created.ID == "" {
		return "", invalidInventory(operation)
	}
	return string(created.ID), nil
}

func (c *Client) SetVMHostname(ctx context.Context, vmID, hostname string) error {
	const operation = "rename OneCloud VM"
	if !decimalPattern.MatchString(vmID) || strings.TrimSpace(hostname) == "" {
		return &Error{Operation: operation, Kind: InputError}
	}
	var result struct {
		Message string `json:"message"`
	}
	return c.do(ctx, operation, http.MethodPost, "/vm/hostname", nil,
		url.Values{"vm_id": {vmID}, "hostname": {hostname}}, &result)
}

// DestroyVM never agrees to an overage or asks to retain addresses. A nil error
// is an explicit destroy acknowledgement, which still requires scoped read-back.
func (c *Client) DestroyVM(ctx context.Context, vmID string) error {
	const operation = "destroy OneCloud VM"
	if !decimalPattern.MatchString(vmID) {
		return &Error{Operation: operation, Kind: InputError}
	}
	var result map[string]json.RawMessage
	if err := c.do(ctx, operation, http.MethodPost, "/vm/destroy", nil, url.Values{"vm_id": {vmID}}, &result); err != nil {
		return err
	}
	for _, field := range []string{"usageHours", "bandwidthOverusage", "bandwidthOverusageCost", "additionalHoursForCharge"} {
		if _, exists := result[field]; exists {
			return &Error{Operation: operation, Kind: OverageError, StatusCode: http.StatusOK}
		}
	}
	var message string
	if json.Unmarshal(result["message"], &message) != nil || message != "Virtual server destroyed" {
		return invalidInventory(operation)
	}
	return nil
}
