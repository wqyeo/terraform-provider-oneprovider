# DevOps and GitLab CI/CD plan

Licensed under [CC BY 4.0](LICENSE.md).

GitLab is the source of record. Use merge-request pipelines for feedback, `main` for integration, and protected SemVer tags to promote the exact archives that passed smoke testing. The deployment target is a provider release, first in GitLab and then, once approved, in the public Terraform Registry. The live acceptance environment is a separate OneCloud sandbox.

## Verified GitLab baseline

Read-only `glab api` inspection on 2026-11-30 found that `wqyeo/oneprovider-terraform-provider` is public and GitLab-hosted instance runners are enabled. `main` is protected: Maintainers can push and merge, and force-push is disabled. No protected tags were listed, and the successful-pipeline merge requirement is off. Configure those protections before relying on them as release gates.

After rollout, GitLab requires a successful pipeline to merge and does not
allow merges on skipped pipelines. Only Maintainers can create `v*` tags.
The credential-free MR and first integration pipelines completed on GitLab-hosted
compatibility runners. A weekly Monday 03:00 UTC schedule runs advisories and
bounded fuzzing on `main`.

| Project runner class | Current tag | Observed status |
| --- | --- | --- |
| Linux amd64, medium | `saas-linux-medium-amd64` | Online |
| Linux amd64, small | `saas-linux-small-amd64` | Online |
| Linux arm64, small | `saas-linux-small-arm64` | Offline |

All three project runners are locked to the project, accept only protected refs and tagged jobs, and report a one-hour maximum job timeout. Hosted runners advertise the same Linux tags. In the sampled `main` pipeline, the protected Secret Detection job ran on a hosted runner with `saas-linux-medium-amd64`. Treat the tag as a compatibility label and verify actual runner placement in GitLab. The sampled pipeline showed Secret Detection only; inspect the merged CI config and job results before treating SAST as an active gate for Go.

Recheck runner inventory and job placement from an authenticated maintainer session. Use the runner and pipeline IDs from GitLab for these lookups:

```bash
glab api --paginate 'projects/wqyeo%2Foneprovider-terraform-provider/runners?per_page=100'
glab api "runners/${RUNNER_ID:?Set RUNNER_ID}"
glab api "projects/wqyeo%2Foneprovider-terraform-provider/pipelines/${PIPELINE_ID:?Set PIPELINE_ID}/jobs"
```

## Runner and platform smoke matrix

| Workload | Execution plan |
| --- | --- |
| Merge-request checks | Use hosted `saas-linux-small-amd64`. Run race/protocol jobs on hosted `saas-linux-medium-amd64` when the small runner lacks capacity. Run fork jobs without parent-project secrets or project runners. |
| Protected, credential-free integration | Use the existing Linux tags with either eligible runner. To select a project runner, add a unique workload tag after qualifying it and verify assignment in a protected pipeline. Keep project runners restricted to protected, tagged jobs. |
| Linux package smoke | Use `saas-linux-small-amd64` and `saas-linux-small-arm64`, both observed online on hosted runners. Use the hosted ARM64 runner while the project ARM64 runner is offline; requalify the project runner before depending on it. |
| macOS package smoke | Hosted `saas-macos-medium-m1` was online for native `darwin_arm64`. No native Intel macOS runner was identified in the inventory. Qualify a trusted Intel runner before advertising native `darwin_amd64` support. |
| Windows package smoke | Hosted `saas-windows-medium-amd64` was online. Qualify it with the actual release ZIP and Terraform CLI before advertising `windows_amd64` support. |
| Live sandbox acceptance | Qualify the medium Linux amd64 project runner as the initial candidate after checking isolation, network reachability, and cleanup. Give it a dedicated tag such as `oneprovider-sandbox`. Keep sandbox credentials off shared-tag jobs. |
| Signing and publication | Use an isolated, qualified signing job with an ephemeral executor or equivalent external signing service. Use a separate publishing job with narrowly scoped release credentials. Keep signing and publication credentials off sandbox runners and ordinary build jobs. |

Hosted status is a snapshot, not proof of scheduling access or available CI minutes. Run credential-free smoke jobs to qualify each platform. Cross-builds alone do not qualify a platform. Keep targets without a runtime smoke test off the supported release matrix.

## Pipeline jobs and promotion

Extend [`.gitlab-ci.yml`](../.gitlab-ci.yml) and preserve its GitLab SAST and Secret Detection includes. Preserve the [protected Secret Detection settings](../.gitlab/ci/secret-detection-protected.yml): fresh clone, disabled cache and dependencies, and the medium Linux tag. Validate merged YAML with [GitLab CI Lint](https://docs.gitlab.com/ci/yaml/lint/) and inspect job lists on an MR, a protected `main` run, and a test tag before making the new jobs mandatory.

| Trigger | Jobs and required results |
| --- | --- |
| Merge request to `main` | Require `lint`, `unit`, `protocol`, `race`, and `docs` per the [validation strategy](testing-and-release.md#merge-request-validation), plus the [security gates](#security-scans-and-gates). Run without OneProvider credentials. |
| Push to protected `main` | Repeat credential-free gates and produce a snapshot build for install verification. Use `workflow:rules` to avoid duplicate push and merge-request pipelines. Allow superseded credential-free runs to be cancelled. |
| Scheduled pipeline on `main` | Run a weekly `govulncheck` scan against current advisories and bounded Go fuzz tests without sandbox credentials. This catches new advisories even when the code has not changed. |
| Protected tag matching `v`-prefixed SemVer | Require the tag's commit to be reachable from `main`. Protect `v*` tag creation for maintainers or the release identity; job rules also validate actual SemVer. Re-run required checks on the tagged commit, build once with pinned GoReleaser, and pass the same archives and manifest through release security checks and smoke tests. |
| Manually approved acceptance and publication on that tag | Run `acceptance_live` against a qualified OneCloud sandbox with the release build. After a clean teardown and all platform smoke jobs pass, run `sign` to sign checksums for those artifacts, then `publish_gitlab` to verify the signature and upload immutable assets. Keep public Registry publication behind a separate approval until configured. |

Set `main` to require a passing pipeline before merge and propose MR-only changes to `main` while retaining a maintainer recovery path. Review changes to CI definitions, release scripts, and dependency pins as carefully as provider code. Use protected environments and restricted manual jobs where available; if required approval or environment protections are unavailable, keep credentialed steps outside ordinary pipelines until an isolated alternative is in place.

Pin Go, Terraform, lint and scan tools, CI image digests where used, and build tools (`terraform-plugin-testing`, `tfplugindocs`, and GoReleaser); use the pinned module requirements and [Go release policy](https://go.dev/doc/devel/release#policy) to select the Go baseline. Use pipeline artifacts and explicit `needs` to pass release archives across jobs. Cache only rebuildable Go downloads/build outputs, keyed by toolchain, architecture and `go.sum`, with protected and unprotected caches separated. Keep MR logs/test reports and snapshots short-lived; keep published release assets immutable. Never cache or upload Terraform state, saved plans, raw API payloads, or credentials.

## Security scans and gates

| Check | Coverage and enforcement |
| --- | --- |
| **Secrets — GitLab Secret Detection + Gitleaks** | Keep [GitLab Pipeline Secret Detection](https://docs.gitlab.com/user/application_security/secret_detection/pipeline/), which uses Gitleaks, for GitLab reports. Add a pinned [Gitleaks](https://github.com/gitleaks/gitleaks) `secret_gate` job whose nonzero result blocks merges and releases; a successful report-producing analyzer job does not establish that no secrets were found. Scan the MR's commits from its diff base, all commits in each push, and the release tree and commits since the previous tag (full reachable history for the first release). Fetch and verify each scan range; fail if it cannot be resolved. Offer the same Gitleaks rules as an optional pre-commit hook. |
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
- **Signing and publication:** Inject the signing key only into the approved signing job; verify signatures against the published key and confirm archives match the sums before upload. Give the publisher only the permissions needed for the chosen GitLab release backend and later the GitHub mirror. Keep secrets out of shell tracing and public job output. If a publish job fails partway, inspect existing assets and their checksums before resuming; do not rebuild a version or replace a published file.
- **Operational ownership:** Maintainers check runner health, queue times, compute quota, and qualification after runner or executor changes. Start troubleshooting a stuck job with its tag set, protected-ref eligibility, runner status, and quota. Investigate failed live jobs for orphaned resources and unblock releases only after verified cleanup. Revoke and rotate credentials if exposed.
- **Release recovery:** A faulty release is corrected with a new tag. Document how users can pin a known-good version where the state schema allows it, or upgrade to a fixed version when state migration prevents downgrade. Consult the [packaging and release plan](testing-and-release.md#distribution) for immutable assets, mirror installation, and Registry publication.
