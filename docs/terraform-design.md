# Terraform provider design

Licensed under [CC BY 4.0](LICENSE.md).

See the [implementation plan](plan.md) for the delivery order and [API contracts](api-contracts.md) for the OnePanel evidence required to finalize schemas.

## Implementation and configuration

Use Go and the [Terraform Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework) with `providerserver.Serve` on protocol 6. Build a `terraform-provider-oneprovider` executable. Target Terraform 1.11 as the initial minimum.

```text
main.go                    Plugin entry point, provider source address and version
internal/oneprovider/      HTTP client, wire types, endpoint methods and typed errors
internal/provider/         Provider configuration, schemas, CRUD, and API-to-state mapping
examples/                  Provider, data source, VM lifecycle, and import configurations
templates/                 Custom sections for generated Registry docs
docs/                      Design and planning; generated Registry docs in standard paths
```

Keep API wire types separate from Terraform models. Use `net/http`, `net/url`, `encoding/json`, and `context` in the client. Keep it internal; check the sibling CLI for compatible contract fixtures before duplicating discovery work, without introducing a runtime dependency on its executable or packages. Inject a test client or transport internally.

Use `ONEPROVIDER_API_KEY` and `ONEPROVIDER_CLIENT_KEY` as the normal credential source. Optional sensitive `api_key` and `client_key` provider arguments enable separately configured aliases. Use the environment pair when both arguments are null; if either argument is configured, require both to resolve to valid explicit values. Diagnose empty or invalid values, including newline/control characters. Treat unknown values separately from absent values and never select environment credentials in their place. Resolve credentials by the time an operation needs the client. Use a separate immutable client per configured provider instance, without mutable global account state or health-check calls in `Configure`. Never repoint an alias with managed resources to a different account. Credentials belong in the runner's secret environment or, for explicitly configured arguments, in ephemeral sensitive variables; `Sensitive` alone does not keep values out of Terraform artifacts.

## Data sources and VM schema

List data sources return maps keyed by the provider's stable string IDs (`projects`, `vms`, `locations`, `sizes`, `templates`). Preserve string IDs, including numeric-looking ones, without floating-point conversion. Return an empty map for a verified empty result; surface malformed data, duplicate identities, incomplete pagination, and access failures as diagnostics. Require `project_uuid` on `oneprovider_vms`; do not fan out across projects. Export only fields useful to configuration and discovery, such as names, IDs, the verified compatibility attributes, and non-secret VM summaries. Fetch on data source `Read`; do not query during static validation.

| Proposed VM attribute | Terraform behavior |
| --- | --- |
| `id`, `vm_id` | Computed strings. Use `id = "<project_uuid>/<vm_id>"` for Terraform identity and import; `vm_id` is the raw identifier used by the API. Verify this encoding is unambiguous for the real IDs before release. |
| `project_uuid` | Required. Reject a change on an existing resource during planning. Verify project membership before operating on a known VM. If it moves externally, preserve the recorded identity and report the mismatch so it can be deliberately re-imported. |
| `hostname` | Required. Manage in place via the hostname route. Validate documented formatting and canonicalization, then compare with the refreshed value to detect drift. |
| `location_id`, `size_id`, `template_id` | Required selectors. Changes require replacement in `v0.1.0`. The API create fields are `location_id`, `instance_size`, and `template`. Refresh and import use the scoped listing's location ID and require exact, unique catalog matches for the plan and template labels from VM detail. An ambiguous label is an error; the provider does not guess a replacement ID. |
| `ipv4_addresses`, `ipv6_addresses`, `status` | Computed, verified non-secret fields only. Return unordered address sets if supported by the detail endpoint. Use `status` for observation, never as desired power state. |
| `ssh_key_ids` | Proposed create-only set of existing public SSH key UUIDs, sent as `ssh_keys` after verifying form encoding and delivery. The quickstart uses existing keys from OnePanel. Describe how changes are handled and do not infer attached keys during import if there is no authoritative read. Discard the password fields returned by create and detail. |

Keep `null`, Terraform unknown values, and explicitly empty values distinct. Normalize only verified API equivalences; ensure Create and Update return state consistent with known planned values. Let Read report observed drift instead of overwriting remote values with configuration. Use `UseStateForUnknown` only for stable immutable identifiers, not for fields such as addresses that can change. Add Framework resource `timeouts` for create, update, and delete after measuring the operation windows; publish defaults and bound each HTTP request by the remaining operation budget.

## VM lifecycle and failure recovery

| Lifecycle step | Implementation |
| --- | --- |
| **Plan** | Validate known inputs locally and mark replacement fields. Reads for refresh and data sources are permitted. Never send a mutation from schema, validation, planning, refresh, or import. For create, check compatibility and project access using verified information before the POST. |
| **Create** | Submit once with the exact documented inputs. Capture the VM ID (or documented operation ID) from acceptance. Reconcile with the verified detail or operation read until the stable identity and promised configuration can be confirmed. Readiness means the managed VM exists with confirmed config, independent of SSH reachability. If optional computed attributes are still pending at that point, return the documented null values and let Read populate them later. |
| **Read** | Resolve the persisted identity and refresh observable fields. Treat `is_installing: 1` without `server_info` as transitional. Call `RemoveResource` only on a verified permanent absence for the correct account/project. If an error can also mean permission loss, check project access with a verified read and preserve state when still ambiguous. Transient failures, uncertain responses, and project mismatch retain state and produce diagnostics. |
| **Update** | Read the scoped VM before modifying it. If the desired hostname already matches the observed value, skip the POST. Otherwise submit the hostname change once and confirm it by reading. On partial failure, retain identity and preserve the last trustworthy state; include newly verified fields where the Framework can persist them. |
| **Delete** | Confirm scope and existence before posting destroy. An already absent VM is success only under the same authoritative absence rule. Never authorize a bandwidth-overage payment implicitly; if the API returns the documented quote, report it and retain state without resubmitting. After acceptance or an ambiguous transport outcome, poll read-only within the deadline to confirm absence. If absence cannot be confirmed, return an error and keep state. |
| **Import** | Strictly parse `<project_uuid>/<vm_id>`, confirm both parts via Read, and populate the same state shape as Create. Never adopt by hostname/IP, send a POST, or accept an inaccessible or wrong-project VM. Support CLI import and the `import` block; a matching configuration must produce no changes. |

Only poll a documented transitional state or bounded visibility delay. Pass cancellation to all requests and polling sleeps. An unconfirmed POST is an unknown outcome, even if the response body could not be decoded. Use verified reads to reconcile it; never automatically replay a POST. If Create obtained a stable ID, return valid best-known state alongside any error diagnostic where supported. Test the real CLI behavior: a failed create can leave tainted state and a subsequent plan can propose replacement. Diagnostics should include the project, available VM or operation ID, and a link or pointer to the recovery docs. With no ID, check the project's inventory and OnePanel before another apply; import only a conclusively identified VM. If a VM is already tracked, refresh and review the plan first. For a verified healthy VM left tainted, document `terraform untaint` after inspecting the object and its tracked state. If the outcome cannot be established, keep the pipeline from retrying apply and resolve it in OnePanel or with provider support.

Use a shared, concurrency-safe client. Terraform can act on different resources in parallel, but two states must not manage the same VM. Recommend a locking state backend and one owner per resource; an in-process lock cannot protect across workspaces. Add endpoint throttling only if verified limits or observed behavior require it.

## Proposed practitioner configuration

These examples illustrate the planned schema. They require the provider to be built and available at the confirmed source address. Obtain real values from the scoped inventory and provisioning data sources and verify the location, plan, template, and access method in OnePanel.

```hcl
terraform {
  required_version = ">= 1.11"
  required_providers {
    oneprovider = {
      source  = "wqyeo/oneprovider"
      version = "~> 0.1.0"
    }
  }
}

provider "oneprovider" {}

variable "project_uuid" {
  type = string
}

variable "location_id" {
  type = string
}

variable "size_id" {
  type = string
}

variable "template_id" {
  type = string
}

data "oneprovider_vm_projects" "available" {}

data "oneprovider_vms" "existing" {
  project_uuid = var.project_uuid
}

resource "oneprovider_vm" "example" {
  project_uuid = var.project_uuid
  hostname     = "vm.example.com"
  location_id  = var.location_id
  size_id      = var.size_id
  template_id  = var.template_id
}
```

To adopt an existing VM, add a matching resource block and import into it:

```hcl
import {
  to = oneprovider_vm.example
  id = "<project_uuid>/<vm_id>"
}
```

Review the plan before apply, especially for replacements and destroy. Replacing a VM creates a new object with new identity and can discard data. Check quotas and any hostname uniqueness constraints before opting into `create_before_destroy`. Consider `prevent_destroy` for critical VMs while the resource remains in configuration.
