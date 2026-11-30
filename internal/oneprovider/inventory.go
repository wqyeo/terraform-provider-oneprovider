// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var (
	uuidPattern    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	decimalPattern = regexp.MustCompile(`^[0-9]+$`)
)

func ValidUUID(value string) bool { return uuidPattern.MatchString(value) }

type Project struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	IsDefault *int   `json:"is_default"`
	Instances *int64 `json:"instances"`
}

type VM struct {
	ID         string  `json:"id"`
	Hostname   string  `json:"hostname"`
	IP         *string `json:"ip"`
	Location   string  `json:"location"`
	LocationID string  `json:"location_id"`
}

func (c *Client) ListProjects(ctx context.Context) ([]Project, error) {
	const operation = "list OneCloud projects"
	var result struct {
		Projects []Project `json:"projects"`
	}
	if err := c.do(ctx, operation, http.MethodGet, "/vm/project/list", nil, nil, &result); err != nil {
		return nil, err
	}
	if result.Projects == nil {
		return nil, invalidInventory(operation)
	}

	seen := make(map[string]struct{}, len(result.Projects))
	projects := make([]Project, 0, len(result.Projects))
	sawVirtualDefault := false
	for _, project := range result.Projects {
		if project.Name == "" || project.IsDefault == nil ||
			(*project.IsDefault != 0 && *project.IsDefault != 1) || project.Instances == nil ||
			*project.Instances < 0 {
			return nil, invalidInventory(operation)
		}
		if !ValidUUID(project.UUID) {
			// OneCloud can include a virtual default with no usable project UUID.
			// Never use it as the scope for inventory or a future VM operation.
			if *project.IsDefault != 1 || strings.TrimSpace(project.UUID) == "" || sawVirtualDefault {
				return nil, invalidInventory(operation)
			}
			sawVirtualDefault = true
			continue
		}
		if !recordID(seen, strings.ToLower(project.UUID)) {
			return nil, invalidInventory(operation)
		}
		projects = append(projects, project)
	}
	return projects, nil
}

func (c *Client) ListVMs(ctx context.Context, projectUUID string) ([]VM, error) {
	const operation = "list scoped OneCloud VMs"
	if !ValidUUID(projectUUID) {
		return nil, &Error{Operation: operation, Kind: InputError}
	}
	var result struct {
		ProjectUUID string `json:"project_uuid"`
		Instances   []VM   `json:"instances"`
	}
	if err := c.do(ctx, operation, http.MethodGet, "/vm/listing/"+url.PathEscape(projectUUID), nil, nil, &result); err != nil {
		return nil, err
	}
	if !strings.EqualFold(result.ProjectUUID, projectUUID) || result.Instances == nil {
		return nil, invalidInventory(operation)
	}

	seen := make(map[string]struct{}, len(result.Instances))
	for _, vm := range result.Instances {
		if !decimalPattern.MatchString(vm.ID) || vm.Hostname == "" || vm.IP == nil ||
			vm.Location == "" || !decimalPattern.MatchString(vm.LocationID) || !recordID(seen, vm.ID) {
			return nil, invalidInventory(operation)
		}
	}
	return result.Instances, nil
}

func recordID(seen map[string]struct{}, id string) bool {
	if _, exists := seen[id]; exists {
		return false
	}
	seen[id] = struct{}{}
	return true
}

func invalidInventory(operation string) error {
	return &Error{Operation: operation, Kind: PayloadError, StatusCode: http.StatusOK}
}
