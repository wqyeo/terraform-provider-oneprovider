# Provider roadmap evaluations

Licensed under [CC BY 4.0](LICENSE.md).

These evaluations use documented routes and response examples from the
2026-11-30 OnePanel API Access export. Live entitlements, absence signals,
and side effects remain unverified.

## Dedicated-server inventory (#13)

`GET /server/list` returns `response.servers[]` with a string `server_id`,
hostname, status, location, and primary IP (`ip_addr`).
`GET /server/info/{server_id}` includes the same summary fields, more specs,
and `root_password`. Both routes include account and billing fields.

Propose `oneprovider_servers` with a map keyed by exact `server_id` and
`id`, `hostname`, `status`, `location`, and `primary_ip` values. Add an
individual detail data source only if it provides a useful additional read.
Verify list/detail identity agreement and entitlements; distinguish empty
inventory, forbidden detail, and authoritative absence. Cover these cases,
duplicate IDs, malformed payloads, and discarded passwords with synthetic
fixtures. Ordering and cancellation remain out of scope.

The manual `verify_dedicated_inventory` job checks the list using the
protected sandbox account. It records whether the list is explicit and empty
or contains unique decimal IDs. To check detail, supply
`ONEPROVIDER_SANDBOX_SERVER_ID` as a sandbox-scoped variable for a server
authorized for this probe. The probe calls detail only if the exact ID
appears in the list. An excluded or absent server does not prove a particular
entitlement rule; verify forbidden and missing detail separately with an
authorized server and appropriately scoped credentials.

## SSH keys and networking (#14)

| Candidate delivery item | Documented evidence and decision gate |
| --- | --- |
| Account SSH public keys | `GET /vm/sshkeys/list` shows `uuid`, `name`, and public `value`. `POST /vm/sshkey/new` takes `key_name` and `key_value`; `edit` also takes `ssh_key`; `delete` takes `ssh_key`. Verify UUID import, duplicate handling, whether edits preserve identity, and deletion effects on guest access. |
| Reserved-IP attachments | `GET /vm/ips/list` shows `ip`, `location`, `instance_id`, and `status`. `POST /vm/ips/add` takes `vm_id` and `ip`; `remove` adds `keep_ip`. Confirm account/VM ownership, location and address-family constraints, billing, and whether detach retains or releases the address. Import by VM identity plus canonical address only if both can be confirmed. |
| OneCloud reverse DNS | `POST /vm/rdns/get` is a lookup taking `ip` and returning one `response.record`. `add` and `edit` take `ip` and `domain`; `delete` takes `ip`. Verify address entitlement, address/record cardinality, hostname normalization, propagation, and whether delete resets a default record. Import by address only when cardinality and entitlements are confirmed. |

Track each viable candidate separately once verified. Use one Terraform
owner per IP association or PTR; avoid also exposing the same binding as
a configurable field of the parent VM or IP resource. SSH key assignment
via `/vm/sshkeys/assign` has no verified binding read-back or revoke
behavior, so it does not yet support declarative guest key attachment.

## In-place VM resize (#15)

`POST /vm/resize` takes `vm_id` and `instance_size`. Its example returns
only `response.message`. VM detail exposes a textual plan label, while the
size catalog exposes IDs. Require authoritative target-size read-back and
pending/completion signals before using this route in Terraform.

Test upgrades and downgrades separately on authorized disposable VMs.
Record supported size pairs, region and storage constraints, downtime,
power-state changes, billing, and recovery. Preserve project and VM
identity and retain replacement planning until coverage exists. Before
delivering in-place semantics, test an upgrade from prior replacement-era
state, a no-op without a size change, and an in-place plan followed by a
no-op for each supported transition.

## Project and tag management (#16)

`GET /vm/project/list` returns `response.projects[]` with a OneCloud
instance count; its UUID scopes `/vm/listing/{project_uuid}`.
`GET /project/listing/` lists general projects with a service count, and its
detail route lists typed service associations. General project writes are
under `/project`. `/tag/listing/{project_uuid}` lists IDs, project UUIDs,
and assignees. The export does not establish OneCloud project mutations or
prove that tags can target OneCloud VMs.

Verify ownership, identity and import, readable bindings, and deletion
cascades before exposing writes. Check default-project restrictions and
whether removal or reassignment changes services, tags, or bindings.
Use distinct OneCloud and general project identities, and a separate
resource for any verified association.

## Public Registry and compatibility (#17, #18)

On 2026-11-30, the public GitHub profile for `wqyeo` returned HTTP 200.
The public `wqyeo/terraform-provider-oneprovider` repository API and the
Registry's `wqyeo/oneprovider` lookup both returned HTTP 404. The public
profile alone does not establish publishing authority. After the pilot,
verify namespace and public repository control, commit and tag agreement,
and the GitLab signature and asset checksums on the GitHub mirror.
Register the key, then verify clean Registry installation and rendered docs.

Proposed v1 policy: support Terraform CLI 1.11 or later on the platforms
proven by native package smoke tests and listed in release notes. Once
released, preserve schema behavior and import IDs in compatible releases.
Deprecate before removal, document configuration and import changes, and
ship versioned state upgraders where needed. Document downgrade limitations
when state upgrades are irreversible. Before v1.0.0, upgrade real state
from a prior release, verify an unchanged plan, and run packaged installation
and authorized lifecycle smoke tests. These require a prior published binary
and state created by it.
