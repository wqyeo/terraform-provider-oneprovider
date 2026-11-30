# DevOps and GitLab CI/CD plan

Licensed under [CC BY 4.0](LICENSE.md).

GitLab is the source of record. Validate merge requests using pipelines on their protected source branches, use `main` for integration, and use protected SemVer tags to promote the exact archives that passed smoke testing. The deployment target is a provider release, first in GitLab and then, once approved, in the public Terraform Registry. The live acceptance environment is a separate OneCloud sandbox.

## Verified GitLab baseline

GitLab-hosted and group runners are disabled for this project. GitLab requires
a successful pipeline to merge and does not allow merges on skipped pipelines.
Only Maintainers can push to `main`, push to protected review branches, and
create `v*` tags. Force-push is disabled. A weekly Monday 03:00 UTC schedule
runs advisories and bounded fuzzing on `main`.

| Project runner class | Current tag | Observed status |
| --- | --- | --- |
| Linux amd64, qualification | `oneprovider-sandbox-qualification` | Online |
| Linux amd64, validation | `oneprovider-ci` | Online |
| Linux arm64 | Not assigned to a CI job | Offline |

Project runners are locked to this project and accept only tagged jobs on
protected refs. For review, protect the source branch with Maintainer-only
push and merge permissions, then push or run a branch pipeline on that ref.
Review fork contributions before putting them on a protected branch; fork
pipelines cannot run in the parent project. Keep direct merge-request
pipeline access to protected runners and variables disabled.

Recheck runner inventory and job placement from an authenticated maintainer session. Use the runner and pipeline IDs from GitLab for these lookups:

```bash
glab api --paginate 'projects/wqyeo%2Foneprovider-terraform-provider/runners?per_page=100'
glab api "runners/${RUNNER_ID:?Set RUNNER_ID}"
glab api "projects/wqyeo%2Foneprovider-terraform-provider/pipelines/${PIPELINE_ID:?Set PIPELINE_ID}/jobs"
```

## Runner and platform smoke matrix

| Workload | Execution plan |
| --- | --- |
| Review and protected integration | Run credential-free checks on the project runner tagged `oneprovider-ci`. |
| Linux package smoke | Use `oneprovider-ci` for Linux amd64. Qualify a project ARM64 runner before advertising Linux ARM64. |
| macOS and Windows package smoke | Add and qualify native project runners before advertising these targets. |
| Live sandbox acceptance | Qualify the medium Linux amd64 project runner as the initial candidate after checking isolation, network reachability, and cleanup. Give it a dedicated tag such as `oneprovider-sandbox`. Keep sandbox credentials off shared-tag jobs. |
| Signing and publication | Use an isolated, qualified signing job with an ephemeral executor or equivalent external signing service. Use a separate publishing job with narrowly scoped release credentials. Keep signing and publication credentials off sandbox runners and ordinary build jobs. |

Run credential-free smoke jobs to qualify each project runner and platform. Cross-builds alone do not qualify a platform. Keep targets without a runtime smoke test off the supported release matrix.

## Pipeline jobs and promotion

Preserve the GitLab SAST and Secret Detection includes in [`.gitlab-ci.yml`](../.gitlab-ci.yml) and the [protected Secret Detection settings](../.gitlab/ci/secret-detection-protected.yml) for a fresh clone without cache or dependencies. Validate merged YAML with [GitLab CI Lint](https://docs.gitlab.com/ci/yaml/lint/) and inspect job lists on a protected review branch, `main`, and a test tag.

| Trigger | Jobs and required results |
| --- | --- |
| Protected review branch targeting `main` | Require `lint`, `unit`, `protocol`, `race`, and `docs` per the [validation strategy](testing-and-release.md#merge-request-validation), plus the [security gates](#security-scans-and-gates). Run without OneProvider credentials. |
| Push to protected `main` | Repeat credential-free gates and produce a snapshot build for install verification. Allow superseded credential-free runs to be cancelled. |
| Scheduled pipeline on `main` | Run a weekly `govulncheck` scan against current advisories and bounded Go fuzz tests without sandbox credentials. This catches new advisories even when the code has not changed. |
| Protected tag matching `v`-prefixed SemVer | Require the tag's commit to be reachable from `main`. Protect `v*` tag creation for maintainers or the release identity; job rules also validate actual SemVer. Re-run required checks on the tagged commit, build once with pinned GoReleaser, and pass the same archives and manifest through release security checks and smoke tests. |
| Manually approved acceptance and publication on that tag | Run `acceptance_live` against a qualified OneCloud sandbox with the release build. After a clean teardown and all platform smoke jobs pass, run `sign` to sign checksums for those artifacts, then `publish_gitlab` to verify the signature and upload immutable assets. Keep public Registry publication behind a separate approval until configured. |

Set `main` to require a passing pipeline before merge and propose MR-only changes to `main` while retaining a maintainer recovery path. Review changes to CI definitions, release scripts, and dependency pins as carefully as provider code. Use protected environments and restricted manual jobs where available; if required approval or environment protections are unavailable, keep credentialed steps outside ordinary pipelines until an isolated alternative is in place.

Pin Go, Terraform, lint and scan tools, CI image digests where used, and build tools (`terraform-plugin-testing`, `tfplugindocs`, and GoReleaser); use the pinned module requirements and [Go release policy](https://go.dev/doc/devel/release#policy) to select the Go baseline. Use pipeline artifacts and explicit `needs` to pass release archives across jobs. Cache only rebuildable Go downloads/build outputs, keyed by toolchain, architecture and `go.sum`, with protected and unprotected caches separated. Keep MR logs/test reports and snapshots short-lived; keep published release assets immutable. Never cache or upload Terraform state, saved plans, raw API payloads, or credentials.

## Security scans and gates

| Check | Coverage and enforcement |
| --- | --- |
| **Secrets — GitLab Secret Detection + Gitleaks** | Keep [GitLab Pipeline Secret Detection](https://docs.gitlab.com/user/application_security/secret_detection/pipeline/) for GitLab reports. The pinned [Gitleaks](https://github.com/gitleaks/gitleaks) `secret_gate` blocks on findings. Scan review branches from their merge base with `main`, each push to `main`, and full reachable history for protected tags. Scan the committed tree in every case. Fail if the scan range cannot be resolved. |
| **Go SAST — GitLab Semgrep analyzer** | Confirm the [GitLab SAST](https://docs.gitlab.com/user/application_security/sast/) template creates a Go-capable analyzer job on applicable MR, `main`, and release pipelines. Require a successful scan and valid report whenever provider Go code is present. Block unresolved High or Critical findings; if the GitLab tier cannot enforce that rule, use a required CI job to read the analyzer report and apply it. Missing reports and analyzer errors fail the gate; Medium and lower findings go to maintainer triage. |
| **Go vulnerabilities — `govulncheck`** | Run [`govulncheck ./...`](https://go.dev/doc/tutorial/govulncheck) against the pinned Go toolchain in MR, `main`, tag, and scheduled pipelines. Block reachable findings in dependencies or the Go standard library unless a reviewed, time-limited exception applies. Scan packaged provider binaries in binary mode and require any finding to be resolved or reviewed before publication; binary mode cannot establish call reachability. Scanner errors or unavailable advisory data are not clean scans. |
| **Release integrity** | Verify the archive contains only the expected binary, license, and approved notices; verify the embedded version and source revision and check signed checksums, including the Registry manifest. Smoke-test the same bytes that will be published. Review new dependencies and CI image changes during merge review. Add container or IaC scanning when the project starts publishing images or maintaining deployment infrastructure. |

At rollout, check whether the initial full-history secret scan has been completed; if not, run GitLab's documented historic scan once on a protected ref. Use full redaction in Gitleaks output and verify redaction before making any finding details available in the public project. Test enforcement in a disposable checkout with synthetic matches and reports: a secret added then removed still fails, a redacted finding is actionable, and an absent or malformed report cannot pass a required gate. Allowlist only specific verified false positives with maintainer review. Record vulnerability exceptions with the finding ID, rationale, owner, expiry, and follow-up. If a real key was committed, revoke or rotate it first and investigate its use; deleting it in a new commit is insufficient.

## Sandbox and release operations

- **Sandbox isolation:** Use disposable VMs in a dedicated OneCloud project. Prefer project-scoped credentials; if the key pair is account-wide, use a separate test account. After qualifying the manual `acceptance_live` job with dummy variables, add `ONEPROVIDER_API_KEY` and `ONEPROVIDER_CLIENT_KEY` as protected, masked and hidden GitLab project variables scoped to the exact job environment `onecloud-sandbox`, with expansion disabled. Use a job-scoped secret manager or a private local run if GitLab cannot enforce the required scope. Keep secrets out of forks and merge-request jobs. Serialize live mutations with a GitLab `resource_group`, bound runtime and cost, and record resource IDs privately. If a create or destroy result is uncertain, verify in OnePanel and complete cleanup before rerunning or publishing. Disable automatic retries for live mutation jobs.
- **Qualification job:** `qualify_sandbox` is manual on protected `main` and uses
  the unique `oneprovider-sandbox-qualification` tag and matching dummy-only
  environment. Its scope check fails if either value is absent or differs from
  the configured dummy pair. The ordinary lint job checks that neither key is
  present. Confirm which executor ran qualification, its isolation and cleanup
  controls, and the protected production environment's permissions before
  wiring a job to `onecloud-sandbox`.
- **Read-only discovery:** A protected `main` push builds the discovery probe
  on the validation runner without OneCloud variables. After dummy
  qualification and executor review, assign `oneprovider-sandbox` only to
  the qualified project runner. A Maintainer can then run the manual
  `verify_onecloud_discovery` job for the authorized project. It uses the probe
  from the same pipeline with an empty checkout and no cache. The probe calls
  only the five documented discovery GET routes and reports sanitized results.
- **Budget preflight:** Check the selected plan's cost, currency, and any
  automatic replenishment before provisioning. [OneProvider's terms](https://oneprovider.com/en/about-us/terms-of-service)
  describe account-wide and OneCloud automatic payments and configurable
  refill minimums. Catalog estimates alone cannot rule out a refill. Confirm
  prepaid headroom and refill settings in OnePanel; never change those settings
  or approve a bandwidth-overage quote as part of Terraform acceptance.
- **Guest access:** When the sandbox runner cannot reach guest SSH, use an
  approved host. Generate the test key on that host and send only its public
  key with the protected Terraform job. Hand off the VM address privately,
  keep the observation window bounded, and verify teardown. Record successful
  authentication separately from the Terraform job result.
- **Signing and publication:** Inject the signing key only into the approved signing job; verify signatures against the published key and confirm archives match the sums before upload. Give the publisher only the permissions needed for the chosen GitLab release backend and later the GitHub mirror. Keep secrets out of shell tracing and public job output. If a publish job fails partway, inspect existing assets and their checksums before resuming; do not rebuild a version or replace a published file.
- **Operational ownership:** Maintainers check runner health, queue times, compute quota, and qualification after runner or executor changes. Start troubleshooting a stuck job with its tag set, protected-ref eligibility, runner status, and quota. Investigate failed live jobs for orphaned resources and unblock releases only after verified cleanup. Revoke and rotate credentials if exposed.
- **Release recovery:** A faulty release is corrected with a new tag. Document how users can pin a known-good version where the state schema allows it, or upgrade to a fixed version when state migration prevents downgrade. Consult the [packaging and release plan](testing-and-release.md#distribution) for immutable assets, mirror installation, and Registry publication.
