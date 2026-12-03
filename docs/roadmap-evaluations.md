# Provider roadmap evaluations

Licensed under [CC BY 4.0](LICENSE.md).

These evaluations use documented routes and response examples from the
2026-11-30 OnePanel API Access export and the linked sandbox observations.
Treat untested entitlement, absence, and side-effect cases as unknown.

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

The [protected list probe][dedicated-probe] verified a nonempty list with
unique decimal IDs. It did not read detail because no dedicated-server ID
was authorized for the probe.

**Decision:** defer dedicated-server data sources. In a [controlled sandbox
run][dedicated-scope-probe], `/server/list` returned a disposable OneCloud VM
by exact hostname and decimal ID, while `/server/info` rejected that same ID.
Require a verified dedicated-service discriminator and a positive dedicated
detail case before exposing this inventory as dedicated-only.

## SSH keys and networking (#14)

| Candidate delivery item | Documented evidence and decision gate |
| --- | --- |
| Account SSH public keys | `GET /vm/sshkeys/list` exposes an opaque `uuid`, `name`, and public `value`. `POST /vm/sshkey/new` takes `key_name` and `key_value`; `edit` also takes `ssh_key`; `delete` takes `ssh_key`. Fresh account inventory verified all three operations, including identifier and fingerprint preservation on rename. |
| Reserved-IP attachments | `GET /vm/ips/list` shows `ip`, `location`, `instance_id`, and `status`. `POST /vm/ips/add` takes `vm_id` and `ip`; `remove` adds `keep_ip`. Confirm account/VM ownership, location and address-family constraints, billing, and whether detach retains or releases the address. Import by VM identity plus canonical address only if both can be confirmed. |
| OneCloud reverse DNS | `POST /vm/rdns/get` is a lookup taking `ip` and returning one `response.record`. `add` and `edit` take `ip` and `domain`; `delete` takes `ip`. Verify address entitlement, address/record cardinality, hostname normalization, propagation, and whether delete resets a default record. Import by address only when cardinality and entitlements are confirmed. |

The [account SSH key resource](resources/ssh_key.md) shipped to `main` in
#19. Live connections to existing guests still worked after [account-key
deletion][ssh-guest-delete] and [rename][ssh-guest-rename]. OneCloud accepted
a new VM request with a deleted key ID, but the new guest rejected that key.
The resource uses exact account identifiers and manages no per-VM assignment.

Keep reserved-IP attachments separate from address reservations. A managed
attachment may detach only if `keep_ip=true` preserves the same reservation
and the resulting billable state is understood. Reject primary IPs and
require an observable VM/project binding. For PTR records, require an
authoritative distinction between no record and an inaccessible address and
verify whether deletion restores a default. Neither resource should also be
configurable on the parent VM. Neither is ready to schedule.

The [CLI networking investigation][cli-networking] covers request forms and
read-back with loopback fixtures. It did not verify API writes live.
The OnePanel export lists `/vm/sshkeys/assign`, while the [public API
overview][public-api] lists `/vm/sshkey/assign`. Neither establishes
authoritative per-VM read-back or revoke behavior. Defer declarative guest
key assignments.

**Decision:** defer IP attachment and reverse-DNS resources.
OneCloud rejected `/vm/ips/add` for a genuinely reserved Amsterdam IPv4 and
a verified online VM in the same location. The [follow-up run][reserved-ip-probe]
confirmed VM teardown and that the address was still reserved and unassigned.
Because no attach succeeded, `keep_ip` retention and billing effects remain
unverified. PTR lookups on both a reserved IPv4 and a [disposable VM's
IPv4][resize-power-probe] returned error envelopes under HTTP 200. These
responses could not distinguish an absent record from a denied lookup.

## In-place VM resize (#15)

`POST /vm/resize` takes `vm_id` and `instance_size`. Its example returns
only `response.message`. VM detail exposes a textual plan label, while the
size catalog exposes IDs. Require authoritative target-size read-back and
pending/completion signals before using this route in Terraform.
The [CLI preflight][cli-resize] observed a location that advertised the
target's size type while excluding the exact size ID. Base eligibility
checks on the exact ID. An advertised plan rate does not establish the
account's charge, and the documented message asking for a reboot does not
say what must reboot or when a change is complete.

Test upgrades and downgrades separately on authorized disposable VMs.
Record supported size pairs, region and storage constraints, downtime,
power-state changes, billing, and recovery. Preserve project and VM
identity and retain replacement planning until coverage exists. Before
delivering in-place semantics, test an upgrade from prior replacement-era
state, a no-op without a size change, and an in-place plan followed by a
no-op for each supported transition.

The first two sandbox runs
confirmed an upgrade from size 70 to 71 in location 187 by reading the
same VM's detail. The [follow-up][resize-power-probe] verified that the VM
reported offline and then online, and rechecked the upgraded plan. The API
still rejected 71 to 70. The 33-second offline-to-online interval measures
control-plane reporting, not guest downtime. Both runs verified teardown.

The [guest verification][resize-guest-probe] in Quito (location 187)
observed the target plan label on the same Debian 12 VM before its guest
disk changed. After one explicit reboot, the disk grew from 10 to 20 GiB
and the filesystem expanded, with the same guest machine ID and root
filesystem UUID. Authenticated SSH samples bracketed the interruption
within 64.1 seconds, while API polls reported the VM online. A separate
71 to 70 attempt returned an API rejection, and the VM stayed at size 71
with the 20 GiB disk. All disposable VMs were verified deleted.

**Decision:** retain replacement for size changes. A target plan label
alone did not prove guest completion. This result covers one upgrade
pair with an explicit reboot; broader transition eligibility and settled
billing remain unverified. Revisit opt-in in-place resize when OneCloud's
completion signals and reboot requirements can be documented.

## Project and tag management (#16)

`GET /vm/project/list` returns `response.projects[]` with a OneCloud
instance count; its UUID scopes `/vm/listing/{project_uuid}`.
`GET /project/listing/` lists general projects with a service count, and its
detail route lists typed service associations. General project writes are
under `/project`. `/tag/listing/{project_uuid}` lists IDs, project UUIDs,
and assignees. The [public API overview][public-api] names separate OneCloud
routes under `/vm/project/{new,assign,delete,edit}`. The names do not
establish their write contracts or deletion effects, or prove that general
tags can target OneCloud VMs.

Decision: keep the existing OneCloud project data source and defer managed
projects, tags, and bindings. The verified OneCloud UUID scopes VM reads;
it is not evidence of ownership in the general service project namespace.
For a general project, a future import would require the exact UUID and
account scope, and default projects must not be adopted as deletable.
For a tag, require an exact tag ID in its general project on read and import.
The reference says tag deletion removes assignments. Project deletion
effects for members and scoped tags are undocumented; a fresh zero-member
and zero-tag check would be necessary but would not establish the cascade.

The [CLI project investigation][cli-projects] verified that the documented
project detail includes typed members but project and tag assignment
writes accept a bare `service_id`. Tag assignees lack a type in the examples.
Neither guarantees correct targeting if a OneCloud VM and dedicated server
share a numeric ID. Do not propose an association resource until the API
can unambiguously select and read back a typed binding and the effect of
unassigning is documented. Any viable binding must have a single Terraform
owner.

## Public Registry and compatibility (#17, #18)

The [public GitHub pilot release][github-pilot] mirrors GitLab's `v0.1.0`
tag and signed assets byte for byte. The pilot was signed with Ed25519, but
the [Registry publishing guide][registry-publishing] documents support for
RSA and DSA signing keys, excluding ECC. Preserve the immutable pilot and
use an approved compatible signing identity for a new release.

After the namespace owner registers the compatible public key and publishes
the provider, use a fresh Terraform working directory with no development
override or filesystem mirror to check
`terraform init`, the provider lockfile, and `terraform providers schema -json`.
Check the rendered Registry overview and the published version's resource
and data source pages.

The [compatibility policy and v1.0.0 release gates](compatibility.md) track
the supported Terraform and platform matrix, schema commitments, and the
prior-release state upgrade required before declaring stability.
The [sandbox upgrade rehearsal][upgrade-probe] used the signed GitLab
`v0.1.0` package and a packaged Linux amd64 development build. It confirmed
no-op plans, stable identity after state refresh, and an empty sandbox after
Terraform destroy. An actual `v1.0.0` candidate must still pass the release
gates on every advertised platform.

[cli-networking]: https://gitlab.com/wqyeo/oneprovider-cli/-/issues/12
[cli-resize]: https://gitlab.com/wqyeo/oneprovider-cli/-/issues/13
[cli-projects]: https://gitlab.com/wqyeo/oneprovider-cli/-/issues/16
[public-api]: https://oneprovider.com/en/api-overview
[dedicated-probe]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18515230898
[dedicated-scope-probe]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18519655951
[ssh-guest-delete]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18522101279
[ssh-guest-rename]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18523164337
[reserved-ip-probe]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18553888902
[github-pilot]: https://github.com/wqyeo/terraform-provider-oneprovider/releases/tag/v0.1.0
[registry-publishing]: https://developer.hashicorp.com/terraform/registry/providers/publishing
[resize-power-probe]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18514567871
[resize-guest-probe]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/work_items/26#note_4383720229
[upgrade-probe]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18517998328
