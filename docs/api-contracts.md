# OneProvider API contracts and verification

Licensed under [CC BY 4.0](LICENSE.md).

Use the workspace's `oneprovider-api` skill, the [public API overview](https://oneprovider.com/en/api-overview), and [OnePanel's API reference](https://panel.op-net.com/api). The supplied **2026-11-30 OnePanel API Access export** documents request parameters and example responses for all first-release routes. The contract notes distinguish synthetic examples from live observations.

## First-release route contracts

| Route | Documented inputs and example response | Still to verify |
| --- | --- | --- |
| `GET /vm/project/list` | No parameters listed. `response.projects` is an array with `uuid` and `name` strings, numeric `is_default` (`0` or `1`), and a numeric `instances` count. | Empty results, permissions, pagination if any, and whether all returned projects are eligible for creation. |
| `GET /vm/listing/{project_uuid}` | The panel marks `project_uuid` optional and lists an optional integer `tag_id` filter. The provider always supplies the UUID in the path. `response` contains `project_uuid` and `instances[]`. Entries show `id`, `hostname`, `ip`, `location`, and `location_id` as strings. | Validate the returned project UUID; distinguish empty inventory from missing/forbidden projects. Confirm pagination, completeness, and visibility after creation. |
| `GET /vm/info/{vm_id}` | Integer `vm_id` in the path. A complete example has `response.server_info` with string `id`, `project_uuid`, `hostname`, `status`, `template`, `plan`, `country` and `city`, alongside `response.ips[]`. Another branch returns `response.is_installing: 1`, `progress`, and `message` without `server_info`. The complete payload includes `rootpassword`. | ID scope, which status/address fields are authoritative, install and visibility transitions, exact missing/forbidden distinctions, and selector read-back for import. |
| `GET /vm/locations` | No filters listed. `response` groups location arrays by region; entries include a string `id`, `region`, `country`, `city`, `available_types`, `available_sizes`, and `available_ips`. | The printed availability examples use brace-delimited lists without JSON key/value pairs. Verify their actual wire types, and how to join them to plan IDs, before exposing compatibility metadata. |
| `GET /vm/sizes` | No filters listed. `response` is an array with string `id`, `name`, `type`, `creation_allowed`, and plan specifications and pricing. `addons[]` is listed per size. | Verify eligibility flags and constraints for a given project and location; the list alone does not guarantee provisionability or cost. |
| `GET /vm/templates` | No filters listed. `response` is an array with string `id`, `name`, and `size`, a `display` object, and a `packages` array in the example. | Verify supported size/location combinations, package requirements, and how VM detail identifies the installed template. |
| `POST /vm/create` | Takes integer `location_id` and `instance_size`, and string `template` and `hostname`. Optional fields: `project_uuid`, `ssh_keys` (array of key UUIDs) or `sshKeySingleUse` (a public key string), `addons`, `package`, `primary_ipv4`, `additional_ipv4`, and `enable_ipv6`. The provider requires an explicit project. Success shows numeric `response.id`, `ip_address`, `hostname`, `message`, and a generated `password`. | Verify form array encoding, SSH delivery, billing and quotas, and that the created ID can be reconciled via detail and inventory. The docs list no create-password input, idempotency key, or completion guarantee. |
| `POST /vm/hostname` | Takes integer `vm_id` and string `hostname`; success returns `response.message`. | Confirm normalization, constraints, when the new hostname appears in reads, and any downtime. |
| `POST /vm/destroy` | Takes integer `vm_id`, boolean `confirm_close` (agreement to pay bandwidth overage), and optional `ips` to keep in the reserved pool. One example reports destruction; another returns `result: "success"` with an overage warning, `usageHours`, `bandwidthOverusage`, `bandwidthOverusageCost`, and `additionalHoursForCharge`. | Verify the unconfirmed request behavior, billing and attachment effects, a trustworthy absence signal, and repeated deletion semantics. An overage quote is not completion or authorization to pay. |

Use the documented envelope (`result: "success"` plus `response`) for offline inventory fixtures. These are minimal synthetic successes; the export does not show empty, incomplete, or forbidden results:

```json
{
  "result": "success",
  "response": {
    "projects": [
      {
        "uuid": "00000000-0000-4000-8000-000000000001",
        "name": "Example",
        "is_default": 0,
        "instances": 1
      }
    ]
  }
}
```

```json
{
  "result": "success",
  "response": {
    "project_uuid": "00000000-0000-4000-8000-000000000001",
    "instances": [
      {
        "id": "12345",
        "hostname": "vm.example.test",
        "ip": "192.0.2.10",
        "location": "Example Location",
        "location_id": "42"
      }
    ]
  }
}
```

Create example IDs are JSON numbers; listing and detail example IDs are decimal strings. Preserve them as exact strings for Terraform and never convert numeric IDs through a floating-point type. VM detail shows a textual `plan` and `template`; it does not show the corresponding creation IDs or a `location_id`. The scoped listing does include `location_id`. The exported plan text matches the catalog's plan name in one sample, but the detail template is a machine label and the catalog example does not establish a matching field. Verify that these sources can recover the proposed import and replacement inputs without guessing.

For live verification, record the date, observed success and error shapes, exact form encoding, entitlements, limits and pagination if known, and how reads confirm writes. Add sanitized or synthetic fixtures under `internal/oneprovider/testdata/` as the client is implemented. Capture destructive behavior only on authorized disposable VMs. Keep the raw export outside the repository and omit password values from any derived examples.

The public overview lists OneCloud project write routes absent from this OnePanel export; confirm those before use and keep them separate from `/project/*`. For SSH key assignment the export documents `POST /vm/sshkeys/assign`, with plural `sshkeys`; the public overview shows a different path. `POST /vm/rdns/get` is a lookup; `GET /support/tickets/{ticket_id}` marks a ticket as read. Verify semantics before using a route during Terraform Read or plan.

## HTTP client contract

- Use `https://api.oneprovider.com` over verified TLS. Set `Api-Key` and `Client-Key` on each request and an identifiable provider user agent. Reject redirects and never reuse API headers on a returned URL. Keep base URL and transport injection internal to tests.
- Use only the documented `GET` or `POST` method. Escape each path parameter as one segment; construct query strings through `url.Values`. Use `application/x-www-form-urlencoded` for writes once the precise keys and array conventions are verified. Preserve exact route paths and trailing slashes.
- Read a bounded response body and decode the typed success payload for the endpoint. The documented convention is HTTP `200` for success and `8xx` with `error.code` and `error.message` for provider failures. Parse an API error object as failure even under `200`. Treat multiple documented payload variants explicitly: installation is a transitional detail response and a destroy overage quote is a separate outcome. If a transport or intermediary rejects a nonstandard status, distinguish the transport error from a decoded HTTP/API error. Unexpected status, HTML, malformed JSON, and missing required fields are failures. Do not map all errors or all `404`s to missing.
- Return typed errors carrying operation, status where available, and allowlisted provider error information. Diagnostics may include a verified non-secret provider code and a sanitized, bounded message; never include raw headers, bodies, credentials, billing details, or VNC/download data. Drop text when it cannot be safely sanitized. Retain context cancellation for prompt shutdown.
- Start without automatic client retries. Poll on verified side-effect-free reads only where needed to reconcile a mutation. If later adding bounded retries, restrict them to verified read operations and documented transient conditions. Do not add idempotency headers, enable automatic replay of mutation bodies, or resubmit a mutation after a timeout without the verified API contract and a reconciliation strategy.

## Release blockers and evidence

The [2026-11-30 sandbox shape probe](https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18475761339)
observed integer JSON IDs in all three catalogs, where the OnePanel examples
used strings. The provider accepts either encoding and retains the exact
decimal digits. The scoped listing echoed the configured UUID and returned
an explicit empty `instances` array. A [follow-up probe](https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18475983936)
found the configured sandbox UUID alongside a non-UUID entry marked as
default. Project discovery omits that entry; it still rejects
non-UUID identifiers on ordinary projects and never falls back to the default.
The same probe found integer entries in each location's `available_sizes`
array. The [corrected live run](https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18476215832)
decoded 68 locations, 45 sizes, and 23 templates. All 670 location-to-size
links matched size catalog IDs, so the location data source exposes
`available_size_ids`. Project/template compatibility, quote currency and
eligibility, pagination behavior beyond the observed responses, and nonempty
or inaccessible VM listings still need separate evidence.

The disposable [lifecycle probe](https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18477073683)
verified nonempty scoped inventory, rename through that inventory, and
empty inventory after destroy. Both scoped listing and VM detail returned
numeric VM IDs, and scoped listing retained a string `location_id`. VM detail
omitted provisioning IDs: its plan and template labels matched the selected
catalog entries in this run. A detail response with identity was followed by
installation-only responses, so a complete shape alone does not establish
guest readiness. After destroy, detail returned API code `810` under HTTP
`200`, repeated on the [third run](https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18477580523).
The provider treats that code alone as ambiguous. After its own destroy,
it also requires explicit acknowledgement, absence from scoped inventory,
and continued access to the project. The third run decoded VM detail
successfully and timed out at TCP port 22 before testing SSH authentication.

The [protected Terraform acceptance run](https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/jobs/18479061445)
then verified create, rename, import, and destroy against one disposable VM.
Plans after initial creation and matching import were empty. An approved host
authenticated with the disposable SSH key to that same Terraform-created VM,
and the scoped VM inventory was empty after teardown. The runner's network
did not change.

For authorized inventory verification in a private environment, supply the
existing scoped credential pair and project UUID through the environment, then
run `ONEPROVIDER_VERIFY_DISCOVERY=1 go test ./internal/oneprovider -run '^TestLiveDiscovery$' -count=1 -v`.
`ONEPROVIDER_SANDBOX_PROJECT_UUID` must identify the authorized OneCloud project.
The test reports collection counts and scope consistency without printing raw
responses or identifiers. Run it with a known empty project to record empty
inventory. Count agreement alone does not prove that no pagination mechanism
exists, or that the project can use any particular combination of catalog IDs.

| Risk | Resolution before publishing the affected feature |
| --- | --- |
| Plan options do not match create/read values | Verify a supported tuple in an authorized test project and import the result. Change the schema before publishing if the API cannot round-trip a proposed selector. |
| VM absence is ambiguous | Test the documented absent, wrong-project, moved, forbidden, and temporarily invisible cases. Keep state when uncertain. Do not ship managed VM deletion without a trustworthy absence check and bounded polling. |
| Accepted or timed-out creation can produce orphan VMs | Confirm the ID or operation ID shape and what can be recovered from an authorized inventory. Test lost response, late visibility and known-ID failure recovery. Document how to find or clean up an orphan without issuing another create. |
| Create and detail return passwords | Verify access with a public SSH key through the documented create inputs. Assert that returned `password` and `rootpassword` values never appear in state, saved plans, outputs, logs, or diagnostics. |
| Destroy can prompt for paid bandwidth overage | Keep the VM tracked when the quote response is returned. Do not automatically set `confirm_close` to true or resend the request. Require a separate approved resolution before any paid deletion; verify the absence and billing effects of an authorized disposable VM. |
