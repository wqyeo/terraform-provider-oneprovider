// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

type VMDetail struct {
	Installing  bool
	ID          string
	ProjectUUID string
	Hostname    string
	Status      string
	Plan        string
	Template    string
	Addresses   []netip.Addr
}

// GetVM verifies the VM and project on complete responses. Installation-only
// responses do not establish the VM's identity or ownership.
func (c *Client) GetVM(ctx context.Context, projectUUID, vmID string) (VMDetail, error) {
	const operation = "read OneCloud VM"
	if !ValidUUID(projectUUID) || !decimalPattern.MatchString(vmID) {
		return VMDetail{}, &Error{Operation: operation, Kind: InputError}
	}
	var result struct {
		Installing *int `json:"is_installing"`
		Server     *struct {
			ID          DecimalID `json:"id"`
			ProjectUUID string    `json:"project_uuid"`
			Hostname    string    `json:"hostname"`
			Status      string    `json:"status"`
			Plan        string    `json:"plan"`
			Template    string    `json:"template"`
		} `json:"server_info"`
		IPs []struct {
			IP   string `json:"ip"`
			Type string `json:"type"`
		} `json:"ips"`
	}
	if err := c.do(ctx, operation, http.MethodGet, "/vm/info/"+url.PathEscape(vmID), nil, nil, &result); err != nil {
		return VMDetail{}, err
	}
	if result.Installing != nil {
		switch *result.Installing {
		case 1:
			return VMDetail{Installing: true}, nil
		case 0:
		default:
			return VMDetail{}, invalidInventory(operation)
		}
	}
	vm := result.Server
	if vm == nil || vm.ID == "" || !ValidUUID(vm.ProjectUUID) ||
		vm.Hostname == "" || vm.Status == "" || vm.Plan == "" || vm.Template == "" || result.IPs == nil {
		return VMDetail{}, invalidInventory(operation)
	}
	if string(vm.ID) != vmID || !strings.EqualFold(vm.ProjectUUID, projectUUID) {
		return VMDetail{}, &Error{Operation: operation, Kind: ScopeError, StatusCode: http.StatusOK}
	}

	addresses := make([]netip.Addr, 0, len(result.IPs))
	for _, row := range result.IPs {
		addr, err := netip.ParseAddr(row.IP)
		if err != nil || addr.Zone() != "" ||
			(row.Type != "ipv4" || !addr.Is4()) && (row.Type != "ipv6" || !addr.Is6()) {
			return VMDetail{}, invalidInventory(operation)
		}
		addresses = append(addresses, addr)
	}
	return VMDetail{
		ID:          string(vm.ID),
		ProjectUUID: vm.ProjectUUID,
		Hostname:    vm.Hostname,
		Status:      vm.Status,
		Plan:        vm.Plan,
		Template:    vm.Template,
		Addresses:   addresses,
	}, nil
}
