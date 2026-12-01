# Provider compatibility and v1.0.0 release criteria

Licensed under [CC BY 4.0](LICENSE.md).

## Supported Terraform and platforms

The pilot uses Terraform plugin protocol 6 with Terraform CLI 1.11 or later.
The Linux amd64 package is the pilot distribution. CI exercises the provider
protocol on Terraform 1.11.4 and 1.17.2. Advertise additional platforms only
after a native smoke test installs and loads the exact release package. Record
the supported Terraform and platform matrix with each release. Qualify any
additional Terraform-compatible runtime separately.

## Stable provider contract

Starting with v1.0.0, compatible releases keep existing resource and data
source names, attribute types, identities and documented lifecycle semantics.
The provider source is `registry.terraform.io/wqyeo/oneprovider`; managed VM
state and import use `<project_uuid>/<vm_id>`. Persist IDs as strings and keep
each managed identity in its original account and project. Document changes
to validation, defaults, drift or replacement behavior that can affect
existing plans.

Deprecate an existing surface in documentation and in the Terraform schema
where supported before removal in a later major release. Give a replacement
and migration path when one exists. Increment the state schema version and
ship an upgrader when the persisted shape changes. Document upgrade order,
whether state can be used with an older provider, and the state backup
required to recover if the migration cannot be reversed. Tag fixes as new
versions; never replace an existing release asset.

## Before declaring v1.0.0 stable

- Publish at least one prior provider release. Verify its signature and use
  the published binary to create or import a disposable VM, apply a matching
  configuration, and check that `terraform plan -detailed-exitcode` returns
  `0`.
- In the same workspace, back up the state privately, retain the configuration
  and provider address, and install the candidate with `terraform init -upgrade`.
  Run a normal plan with refresh and require exit code `0`. Compare the tracked
  project UUID, VM ID and resource address before and after; do not remove or
  re-import the resource to get a passing plan. Exercise each state upgrader
  with state from a release that wrote that schema.
- Use the exact signed candidate archives to test clean installation,
  lockfile/checksum handling, and schema loading on each advertised platform.
  Run the protocol suite at the support floor and the latest supported
  Terraform release. Run authorized packaged lifecycle acceptance with create,
  no-op plan, hostname change, import/no-op, and verified destroy.
- Record release versions, package checksums, Terraform versions, native
  platforms, no-op and identity checks, and teardown results. Do not publish
  state, plan files or live inventory as evidence.
