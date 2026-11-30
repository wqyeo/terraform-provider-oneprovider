# OneProvider Terraform provider: implementation plan

Planning documentation: [CC BY 4.0](LICENSE.md). Provider code and CI configuration: [Apache-2.0](../LICENSE).

Build an unofficial Terraform provider for OneProvider. The first release, `v0.1.0`, should let a user discover OneCloud projects and provisioning options, create a VM in an existing project, manage its hostname, import an existing VM, and destroy a VM under Terraform management. A second plan after a successful apply or a matching import should show no changes.

This is a design for a repository that currently contains a GitLab scaffold. The provider source address is `registry.terraform.io/wqyeo/oneprovider`; Terraform schemas and examples are proposed. The [OneProvider API contract](api-contracts.md) identifies what must be verified before they ship.

## First release

| Terraform type | Kind | User workflow |
| --- | --- | --- |
| `oneprovider_vm_projects` | Data source | List accessible OneCloud projects with stable UUIDs. |
| `oneprovider_vms` | Data source | Find existing VM IDs in one explicitly selected OneCloud project. |
| `oneprovider_vm_locations` | Data source | Get the location identifiers accepted by VM creation. |
| `oneprovider_vm_sizes` | Data source | Get available plan identifiers and verified compatibility metadata when available. |
| `oneprovider_vm_templates` | Data source | Get OS template identifiers and verified compatibility metadata when available. |
| `oneprovider_vm` | Managed resource | Create, refresh, rename, import, and destroy a OneCloud VM. |

Require an explicit project UUID. Keep OneCloud projects (`/vm/project/list`) distinct from general service projects (`/project/listing/`); never fall back to the deprecated `/vm/list`. Verify guest access through the documented create-time SSH key option. The first release uses existing keys and does not manage the keys themselves or expose provider-generated VM passwords.

VM creation can incur charges and deletion is irreversible. Terraform's plan and apply are the approval flow for normal lifecycle operations. If OneProvider quotes a bandwidth-overage fee at destroy time, keep the VM in state and require a separate decision before paying it. Changing a VM's location, size, or OS template in `v0.1.0` is planned as a replacement, subject to reliable selector read-back. Project changes are rejected for existing VMs; there is no implicit move or cross-project replacement. Power controls, reinstall, and other one-shot operations are outside the managed VM resource.

## Implementation order

| Milestone | Work | Exit criteria |
| --- | --- | --- |
| **M0 — Scaffold and scoped inventory** | Use the OnePanel inventory contracts to build fixtures for the Go module, provider registration, API client, project list, and project-scoped VM list. Add credential-free GitLab lint, test, secret scanning, SAST, and dependency checks. | Terraform loads the plugin and reads both data sources against synthetic or sanitized fixtures. Empty listings, credentials, redirects, auth failures, and the documented `8xx` convention are covered. Verify remaining inventory behavior in authorized read-only smoke tests before shipping. Verify runner placement and show that required test or security failures block a sample merge request. |
| **M1 — Provisioning lookups and import** | Add locations, sizes, and templates. Implement VM state mapping and read/import against the verified VM detail contract. Exercise this slice before adding writes. | Data source IDs map to the create inputs; matching configuration for an imported VM gives an empty plan. Wrong-project, moved, forbidden, transient, and explicitly missing cases are distinguishable as specified in the design. |
| **M2 — Managed VM and `v0.1.0`** | Add create, hostname update, delete, and bounded reconciliation. Generate schema docs and add protected sandbox, package, sign, and publish jobs. | An authorized disposable-VM run demonstrates create, no-op plan, rename and drift, import, and destroy. Offline tests cover timeouts, ambiguous writes, and state retention. Signed release archives pass install smoke tests from the intended release channel. |
| **M3 — Networking and dedicated-server inventory** | Start with dedicated-server list/details and verified SSH key CRUD. Add reverse DNS, address assignments, and in-place VM resize where they can be observed reliably. Release these independently as their contracts are verified. | Each managed object or binding has a stable identity, refresh, import, and safe deletion. Resize direction, charge, downtime, and confirmation of the resulting plan size are documented and tested. |
| **M4 — Organization and further declarative features** | Evaluate general projects, tags and assignments, OneCloud project management, image snapshots, and other durable VM settings or add-ons. | Validate scope, ownership, deletion cascades, entitlement, cost, and drift for each proposed resource. Document and test migration from earlier schemas where applicable. |
| **M5 — `v1.0.0`** | Stabilize supported version ranges, resource and import identities, schema compatibility, and maintenance of fixtures and releases. | At least one prior released state is covered by an upgrade test, schemas and import IDs are documented as compatibility commitments, and supported platform builds pass install and lifecycle smoke tests. |

## Boundaries for later API coverage

| API area | Terraform fit and decision |
| --- | --- |
| Dedicated servers and catalogue | Inventory of existing services and catalogue entries may be data sources. Do not represent a dedicated server as a managed resource until ordering, ownership and asynchronous cancellation have safe lifecycle semantics. Leave orders, carts, payments, and cancellation requests outside the roadmap for managed resources. |
| VM networking, SSH keys, and images | Consider separate resources for `oneprovider_vm_rdns_record`, `oneprovider_vm_ip_assignment`, `oneprovider_ssh_key`, and `oneprovider_vm_image`. Establish whether an attachment is independently observable and whether deleting it removes or releases anything billable. Never manage the same attachment through both a VM attribute and a separate resource. |
| Projects and tags | Design distinct types for general service projects and OneCloud projects. Prefer separate assignment resources where the API can read the binding by both IDs and reverse it without deleting either object. Confirm deletion cascades before import or apply support. |
| VM and server actions | Leave reboot, power, rescue, reinstall, restore, ISO mounting unless verifiably declarative, and credential resets to operational tooling. Evaluate explicit Terraform actions separately if there is a clear need; never simulate an action with recurring resource CRUD. |
| Account, support, abuse, VNC, billing | Keep sensitive account records, credential retrieval, support and abuse replies, and payment operations outside the provider. Some apparent reads have side effects: ticket detail marks the ticket as read. |

## Maintainer decisions before implementation and release

| Decision | Proposed default and when to settle it |
| --- | --- |
| Registry publishing ownership | Use `registry.terraform.io/wqyeo/oneprovider` for development builds and the GitLab pilot mirror. Before public Registry publication, verify the publisher controls the `wqyeo` GitHub namespace and can select its public `terraform-provider-oneprovider` repository in the Registry. |
| Project identity | Identify the provider as unofficial. Review OnePanel API terms and confirm distribution and naming permissions where unclear before public publication. |
| Test account | Obtain an authorized non-production credential pair, a dedicated OneCloud project, a compatible location/size/template, and a test budget. This is required for the live release gate; offline development uses fake credentials. |
| Provider and API compatibility | Target Terraform CLI `>= 1.11` and protocol 6. Add other runtimes to the support matrix only after separate compatibility testing. Pin the Go toolchain, Plugin Framework, and build tools at scaffolding; finalize import identity, read-after-write semantics, and supported inputs during M0–M2. |

Continue with the [Terraform design](terraform-design.md), [API verification checklist](api-contracts.md), [testing and release plan](testing-and-release.md), and [DevOps and GitLab CI/CD plan](devops-ci-cd.md).
