# Testing, packaging, and release

Licensed under [CC BY 4.0](LICENSE.md).

See the [implementation plan](plan.md) for milestone gates and the [DevOps and GitLab CI/CD plan](devops-ci-cd.md) for pipeline jobs, runner placement, and deployment controls.

## Verification strategy

| Layer | Required checks |
| --- | --- |
| Client unit and HTTP tests | Use `httptest` with fake credentials. Assert exact methods, paths, escaped IDs, form/query encodings, user agent and required headers. Exercise `200` plus error envelope, `8xx`, auth failure, redirects with no second request, malformed and oversized payloads, cancellation, and deadlines. Verify secrets are redacted. |
| Schema and mapping tests | Test credential precedence and alias isolation, validation of known/null/unknown values, typed IDs, stable collection ordering and set semantics, import parsing, and round-trip state mapping. Check no credentials or extra response fields enter Terraform state. |
| Terraform protocol tests against a fake API | Use `terraform-plugin-testing`, a protocol 6 provider factory, and loopback HTTP. Exercise data sources, clean apply and empty re-plan, hostname update and out-of-band drift, import, missing resource refresh, replacement flags, project change rejection, and destroy. Assert zero API calls during static validation and no writes during plan, refresh, or import. |
| Recovery and concurrency regression tests | Simulate delayed visibility and deletion, forbidden/moved VM, known and unknown create IDs on timeout, reads that fail after accepted writes, cancellation during polling, and retries across separate Terraform runs. Assert no blind duplicate POST, preserved state/ID on ambiguous outcomes, expected Terraform taint behavior, and account isolation under parallel reads. |
| Secret handling and parser regressions | Use fake sentinel credentials in headers and simulated VM create/detail password fields. Assert they never appear in Terraform diagnostics, provider logs, state, or saved plans. Cover installation-only detail and overage quotes returned under `result: "success"`. Fuzz response decoding, import ID parsing, and redaction with synthetic inputs; run seed cases in ordinary CI and bounded fuzzing in scheduled pipelines. |
| Live acceptance | Run separately with explicit opt-in, an authorized sandbox account and project, a compatible plan, and capped budget. Use unique test hostnames, serialized mutations, teardown checks, and record created IDs privately for cleanup. Confirm both no-op and imported plans and that teardown removed the VM. Run out-of-band drift and destructive tests only on that run's disposable VMs. |
| State compatibility | When a schema changes, load representative state from the previous released version in the harness. Verify IDs survive migration, a matching config produces a no-op plan, and refresh still finds the same remote object. |
| Release artifacts | Test the supported minimum Terraform CLI and latest stable, and install and load the actual packages on each advertised platform. From a clean working directory test `terraform init`, lockfile/checksum behavior, and `terraform providers schema -json`. Run a representative workflow with the release build before promotion. |

## Merge-request validation

| Job | Required checks |
| --- | --- |
| `lint` | Require no `gofmt` diff, run `go vet ./...` and pinned [Staticcheck](https://staticcheck.dev/) (`staticcheck ./...`), and check Go module metadata with `go mod tidy -diff`. Run `terraform fmt -check -recursive examples`. Run ShellCheck on maintained shell scripts once added. Validate changes to the merged GitLab configuration with CI Lint, including job rules for MR, `main`, and tag pipelines. |
| `unit` and `race` | Run `go test ./...` with coverage reporting for review and `go test -race ./...` on a Linux runner with cgo and a C compiler. Use table-driven cases for request/response shapes and state mapping; track coverage trends and require regression tests for lifecycle fixes. |
| `protocol` | Run real Terraform CLI tests against localhost at the minimum and latest supported versions. Explicitly enable the harness and verify tests ran rather than being silently skipped by its acceptance-test opt-in. For CLI no-op assertions, use `terraform plan -detailed-exitcode` and require `0` (`1` is failure; `2` means changes). |
| `docs` | Stage the candidate plugin in a temporary filesystem mirror. Run `terraform init -backend=false` and `terraform validate` in clean copies of the examples without API credentials, then regenerate provider docs and fail on unexpected diffs. Exercise verified example behavior against the loopback API in the protocol suite. |

Merge-request and default-branch jobs use synthetic or sanitized fixtures and require no live OneProvider access. Keep public test output limited to scrubbed logs, coverage, and test outcomes. Use per-test state directories and deterministic fake responses for failure cases; assert request counts and state as well as returned diagnostics. See [security scans and gates](devops-ci-cd.md#security-scans-and-gates) for the required scanner jobs and failure policy.

## Local development and generated docs

Build the provider with `go build -o <plugin-dir>/terraform-provider-oneprovider .` (use `.exe` on Windows). Point a session-specific `TF_CLI_CONFIG_FILE` at a [development override](https://developer.hashicorp.com/terraform/cli/config/config-file#development-overrides-for-provider-developers) for the source address. With only this provider, skip `terraform init` while using an unpublished development override; test `init` separately through a local filesystem mirror. Use fake credentials only with the loopback test harness. Supply sandbox credentials for authorized live example runs.

Generate user-facing documentation with [`tfplugindocs`](https://github.com/hashicorp/terraform-plugin-docs) from schema descriptions, `examples/`, and templates. Follow the [Registry directory structure](https://developer.hashicorp.com/terraform/registry/providers/docs#directory-structure): `docs/index.md`, `docs/resources/vm.md`, `docs/data-sources/*.md`, and guides as needed. Keep this plan and its linked design notes separate from generated docs. Verify the generator preserves them or generate to a staging directory and copy only generated files into `docs/`. Put authentication, supported versions, install, import, timeout and replacement behavior, and ambiguous-operation recovery in the user documentation.

## Distribution

Maintain user-facing changes under `Unreleased` in [CHANGELOG.md](../CHANGELOG.md).
Before tagging, move those entries to a dated version section, update the
comparison links, and use that section as the source for the GitLab release notes.
The tagged package job extracts that exact section into its `_release_notes.md`
artifact and fails if the section is missing, empty, undated, or duplicated.

1. **Use the selected source address.** Configure `registry.terraform.io/wqyeo/oneprovider` for both local builds and signed GitLab pilot builds. Terraform configurations can use the shorthand `wqyeo/oneprovider`. Document packed layout as `<mirror-root>/registry.terraform.io/wqyeo/oneprovider/terraform-provider-oneprovider_<version>_<os>_<arch>.zip`, signature verification, and a CLI mirror configuration excluding this address from direct discovery before publication. If a different source address becomes necessary after pilot distribution, document a state migration using `terraform state replace-provider`.
2. **Build on protected SemVer tags.** Use pinned GoReleaser to build archive names and binary names matching [Registry packaging](https://developer.hashicorp.com/terraform/registry/providers/publishing#manually-preparing-a-release). Start with Linux and macOS on `amd64` and `arm64`, plus Windows `amd64`, subject to the [runner and platform smoke matrix](devops-ci-cd.md#runner-and-platform-smoke-matrix). Include Apache-2.0 and required third-party notices. Publish a protocol `6.0` Registry manifest, SHA-256 sums covering the archives and manifest, and a detached binary GPG signature of the sums. Publish the public verification key.
3. **Publish pilot artifacts in GitLab.** Attach immutable archives, checksums, signatures, manifest, and release notes to the GitLab release. Test an actual mirror install using those artifacts. Keep package contents and checksums identical across distribution channels for a given source address and version.
4. **Publish to the public Terraform Registry.** Keep GitLab as the source of record. The [public publishing workflow](https://developer.hashicorp.com/terraform/registry/providers/publishing) requires a public GitHub repo named `terraform-provider-oneprovider`, a matching `v`-prefixed SemVer tag, and a finalized GitHub release. Mirror the source commit and tag, and attach the same signed assets. Use [HCP Terraform public namespace management](https://developer.hashicorp.com/terraform/cloud-docs/users-teams-organizations/organizations/public-namespace) to register the approved RSA public key and publish the GitHub repository. Keep the signing key private and leave earlier release signatures intact. Verify `terraform init` and the rendered Registry docs from a clean configuration. A GitLab release by itself does not publish to the public Registry.

The current package job stages only Linux amd64. Add targets to the
advertised matrix once the same ZIPs pass native smoke checks. The package
and smoke jobs do not publish or sign. After verified teardown and all
gates pass, a qualified signer can produce the detached signature from the
tagged pipeline's exact `SHA256SUMS`:

```sh
gpg --local-user "$APPROVED_PRIMARY_FINGERPRINT" --detach-sign "$CHECKSUMS"
bash .gitlab/ci/verify-signature.sh \
  "$CHECKSUMS" "$APPROVED_PUBLIC_KEY_FILE" "$APPROVED_PRIMARY_FINGERPRINT"
```

For each release, record the tested Terraform/platform ranges, notable API limitations, schema changes, and any upgrade instructions. For compatible schema changes, increment the schema version when needed and implement state upgraders; exercise upgrades using state from a prior release. Use a new tag for fixes rather than replacing existing archives. Pin pilot deployments to tested versions and keep the dependency lockfile in version control.

## Install from GitLab

Download the Linux amd64 ZIP, manifest, `SHA256SUMS`, detached `.sig`, and
public key from the [v0.2.0 GitLab release](https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/releases/v0.2.0)
into one directory. Obtain the trusted primary fingerprint independently
from the maintainer. From a trusted checkout of this repository, verify the
downloaded files and copy the ZIP into a packed mirror:

```sh
download=/absolute/path/to/downloads
mirror=/absolute/path/to/mirror
prefix=terraform-provider-oneprovider_0.2.0
bash .gitlab/ci/verify-signature.sh "$download/${prefix}_SHA256SUMS" \
  "$download/oneprovider-signing-key.asc" "$APPROVED_PRIMARY_FINGERPRINT"
```

Continue only after verification succeeds:

```sh
provider_dir="$mirror/registry.terraform.io/wqyeo/oneprovider"
mkdir -p "$provider_dir"
cp "$download/${prefix}_linux_amd64.zip" "$provider_dir/"
```

Set `TF_CLI_CONFIG_FILE` to a session-specific Terraform CLI configuration
like this one, using the mirror's absolute path:

```hcl
provider_installation {
  filesystem_mirror {
    path    = "/absolute/path/to/mirror"
    include = ["registry.terraform.io/wqyeo/oneprovider"]
  }
  direct {
    exclude = ["registry.terraform.io/wqyeo/oneprovider"]
  }
}
```

Use `source = "wqyeo/oneprovider"` and `version = "= 0.2.0"` in the
configuration's `required_providers` block. Run `terraform init`, keep
`.terraform.lock.hcl` in version control, and run `terraform providers schema -json`
to confirm that Terraform loads the plugin. Terraform may label the mirror
install unauthenticated; the detached signature check above authenticates
the archive before installation.

For the original v0.1.0 pilot, use the
[installation guide at that tag](https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/blob/v0.1.0/docs/testing-and-release.md#install-the-gitlab-pilot)
and its matching public key.
