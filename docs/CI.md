# Contributor workflow and CI

## Development and merge policy

Use short-lived branches from current `main`, one focused PR per change, and a Conventional Commit title such as `fix(api): reject invalid tokens`. CI validates the title on PR creation, new commits, reopening and metadata edits. The squash commit drives Release Please, so preserve that validated title when merging. A `!` requests a breaking release. Avoid long-lived `develop` or release branches for this single-maintainer project.

Repository settings observed on 2026-10-23 allowed only squash merges, used the PR title for the squash commit and deleted merged branches. Check live repository settings for enforcement and [the CI workflow](../.github/workflows/ci.yml) for job definitions. The project requires a PR, resolved review threads, linear history, and the aggregate [CI result](#ci-jobs) from the GitHub Actions app (integration ID 15368), with the branch up to date. It blocks deletion and force pushes, with no bypass actors. Zero required human approvals is intentional for personal maintenance; review the diff and evidence before merging. A repository setting, rather than workflow YAML, enforces this policy. Do not merge on an earlier commit's green checks. [GitHub required-check semantics](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks).

For every tracked change, including documentation, use this delivery procedure:

1. Work on a dedicated branch with focused changes. Refresh `origin/main` and
   inspect the complete task diff:

   ```sh
   git fetch origin main
   git status --short
   base=$(git merge-base HEAD origin/main)
   git diff "$base"
   git diff --cached "$base"
   git ls-files --others --exclude-standard
   ```

   Compare both the working tree and index against the merge-base so staged
   changes remain visible even if undone only in the working tree.
   Read the contents of every relevant new file listed by `git ls-files` too.
2. Launch a code-review subagent with the request, repository instructions,
   merge-base, complete diff and validation results. Apply actionable findings,
   rerun affected checks and re-review corrections until none remain. Interface
   changes also require the [design review](#design-review) below.
3. Complete the [applicable local checks](../AGENTS.md#development-workflow).
   Stage only intended files, inspect them for generated evidence and scan the
   staged changes for secrets with the pinned, redacted Gitleaks hook:

   ```sh
   git diff --cached
   git diff --cached --check
   pre-commit run gitleaks
   ```

   See [hook setup](#local-pre-commit-hooks) for prerequisites. Commit with a
   Conventional Commit message, push and create/update a PR to `main`. Record
   resulting behavior, compatibility impact, checks, secret scanning, review
   outcome and any rejected recommendation with its concrete rationale in the PR.
4. Keep the branch current with `origin/main`. Resolve conflicts autonomously,
   reading both sides to preserve intended behavior and unrelated changes; verify
   no conflict markers remain. Conflict resolutions, subsequent changes and CI
   fixes require renewed subagent review and applicable local checks before
   pushing, then CI on the latest pushed commit.
5. Once review is complete and every required check succeeds, verify the PR is
   conflict-free, up to date and still at the validated head. Squash-merge
   automatically without asking for confirmation, using the validated PR title
   and respecting branch protection. A changed head requires renewed review,
   local validation and CI; pending, failed, cancelled or skipped required checks
   do not authorize merge. Verify the merged state and report the PR link, review
   outcome, CI result and any blocker.

This procedure is an agent delivery responsibility, not a new GitHub Actions
merge workflow; eligible Renovate PRs use GitHub's native auto-merge, described below.

For a normal PR, merging updates `main` and may update a Release Please PR. Release Please version PRs still require an explicit publication request before merging: merging one authorizes publication, so review its version and notes first. Release tags matching `v*` cannot be updated or deleted under the separate active tag ruleset.

### Design review

For interface changes, launch the project-local
[`design-reviewer`](../.claude/agents/design-reviewer.md) Claude Code subagent.
Supply the request, merge-base, complete diff, validation results and a disposable
preview or before/after evidence. Its project hooks in
[.claude/settings.json](../.claude/settings.json) run
[scripts/design_review_gate.py](../scripts/design_review_gate.py): the Stop hook
blocks a Claude turn once for each interface diff against the merge-base with
`origin/main` (`frontend/`, `internal/webui/`, `extension/`, `DESIGN.md` or the
README preview, excluding tests) that the named `design-reviewer` subagent has not
seen, and again after any later edit, so corrections are re-reviewed too. Set
`POCKETMARK_SKIP_DESIGN_REVIEW=1` only for sessions that are not delivering the
change.

The reviewer renders changes with
[scripts/design_preview.py](../scripts/design_preview.py): a disposable
loopback PostgreSQL cluster, server, MFA account and synthetic bookmarks in a
private directory outside the repository. It requires `make build` and PostgreSQL 18
server binaries (`initdb`, `pg_ctl`, `postgres`) on PATH. Apply actionable findings
and re-review corrections; record inspected surfaces, states and unverified coverage
in the PR.
Current design rules belong to [DESIGN.md](../DESIGN.md); generated evidence stays
outside version control.

For branding changes, inventory and verify initialization, sign-in/MFA,
library/navigation, settings, API documentation, favicon/installable app, extension
and README in both themes and desktop/phone layouts where applicable. Verify
packaged assets and run `python3 scripts/sync_ui_assets.py` to check shared assets.

## Local preflight and failure records

Run `make preflight` when preparing validation or diagnosing an environment failure. It reports the configured tools, cache and temporary storage, loopback access and installed frontend/browser prerequisites. Run the applicable checks after resolving any missing prerequisite. The four local Make targets and the required CI jobs remain the delivery gates.

When a check fails, record one short entry in the PR validation section, or in ignored `reports/` for a local investigation. Include the revision and base, stage and host, brief error signature, expected and observed result, comparison on the unchanged base (or “untested”), disposition and next action. Use the first failing operation as well as the final exit. Distinguish a blocked environment, an expected probe result and a failed behavior assertion. Keep transcripts, request content and credentials out of the entry.

Example: `revision <head>, base <base> | Chromium on macOS | selection-count-timeout | expected one selected and reader closed, observed zero | reproduced on base | open | check native modifier`.

Review the next ten changes that exercise these checks. Count recurring signatures and how many failures could be classified from the first run. Use those counts to decide which recipes need improvement.

## CI jobs

`ci.yml` validates pull requests, manual dispatches and the weekly schedule. It is
also reusable through `workflow_call`, with an explicit source revision. Ordinary
main pushes run `release.yml`: Release Please prepares a version PR without
creating a tag. A merged version PR starts the full validation workflow before
any tag or distribution build is created.

| Validation | Checks |
| --- | --- |
| PR title | Commitlint on the squash commit title; runs on every PR, including Markdown-only ones. |
| Quality | Formatting/vet, checksums/tidy, syntax, actionlint, GoReleaser configuration, and the Python and expression regressions for workflows and release scripts. |
| Security | Redacted Gitleaks, reachable Go vulnerabilities, npm audits, Swagger vendor equality and Retire.js. |
| SAST | Parallel full CodeQL analysis for Go and JavaScript; findings or incomplete results block. |
| Tests | Native Go race tests on AMD64, and on ARM64 when the [scope](#validation-scope) asks for it. |
| Web and extension | JavaScript tests, production frontend with a disposable server, Chromium selectors and extension ZIP validation, once on AMD64. |

### Validation scope

A `Changes` job lists the PR's files (including rename sources) through the API and selects a scope:

| Scope | Changed files | Jobs |
| --- | --- | --- |
| `none` | Only Markdown under `docs/`, the repository root, `.github/` or `.claude/`. | PR title. |
| `light` | The above plus `release.yml`, `renovate-config.yml`, `.github/renovate.json5`, `.pre-commit-config.yaml`, `version.txt` or `.release-please-manifest.json`. | PR title, Quality, Security. |
| `full` | Anything else, or an empty file list. | Everything. |

Markdown under `internal/webui/` (embedded) and `extension/` (packaged) counts as code, and so does
`ci.yml` itself. A PR at the API's 3000-file listing limit is always `full`. No SAST, Go or browser test reads the `light` files; Quality lints the workflows and
runs their Python and expression regressions, so keep those tests in Quality. The PR title check runs
on every PR.

In the `full` scope a PR runs the Go tests on AMD64 only, unless it changes `go.mod`, `go.sum`,
`frontend/package.json`, `frontend/package-lock.json`, `ci.yml` or a `_amd64`/`_arm64` Go or
assembly file; ARM64 repeats the same suite on a second runner.

Schedule, dispatch and `workflow_call` runs always validate everything on both architectures. The one
exception is a dispatch on a `release-please--*` branch, which `release.yml` sends after updating the
version PR: the scope then comes from that branch's comparison with `main`, normally `light`
(changelog, version and manifest). The merged version PR is still validated in full, through
`workflow_call`, before any tag exists, and the `CI` job rejects any smaller scope for such a call.
That full run, the first on both architectures for ARM64-exempt PRs, happens after the merge: run
`gh workflow run ci.yml --ref main` and wait for it [before merging a version PR](RELEASE.md#publish-a-version).
The workflow itself must keep running (no `paths-ignore`), otherwise the required `CI` check would stay
pending and block merging.

The final **CI** job depends on every validation job and rejects failed or cancelled
results; it accepts a skipped job only when the scope excludes it. Configure the **Protect main** ruleset to require this stable
`CI` check from GitHub Actions with strict branch updates. Migrating an existing
ruleset requires replacing the previous nine check names, including the removed
`Build (amd64)`, `Build (arm64)` and `Extension` checks. Workflow YAML does not
update repository rulesets. Architecture matrices use `fail-fast: false`.

### Go caches and timings

Go toolchain setup uses `actions/setup-go` with its native module/build cache,
keyed from `go.sum`. Go handles compilation settings such as race instrumentation.
Static distribution builds set `CGO_ENABLED=0`. Caches are disposable accelerators, never release
artifacts; no cache hit skips tests, and `-count=1` remains enabled.

Each native test job emits package execution times and the twenty slowest tests
to its Actions summary. These exclude compilation, and parent/subtest times
must not be added. Tests run with the race detector, atomic coverage and a disposable PostgreSQL 18 service.
Route-only fixtures reuse a precalculated synthetic password hash, checked once
against the production KDF; actual authentication tests still use the real KDF.
Databases and session state remain disposable and independent per test.

Actions use full commit SHAs; tool modules, pre-commit hooks and the Gitleaks engine are version-pinned. PR/main CI has read-only permissions and never builds or publishes Docker images. Superseded branch runs are cancelled; release validations are not cancelled by later merges. Coverage, container evidence and release bundles are retained for seven days.

No workflow runs the Renovate app or executes PR code for dependency updates; the Quality job only validates its configuration. Release Please can maintain version PRs/drafts and dispatch CI on its branch. GitHub publication receives `contents:write`; only release image build/index jobs receive `packages:write`. Publication uses the short-lived `GITHUB_TOKEN` and needs no personal token or additional registry secret.

The module toolchain baseline is declared in `go.mod`; the Docker builder version is declared separately in `Dockerfile`. Review their alignment when either changes and keep both toolchains patched. A numerically newer Go minor version does not imply its patch level contains every security fix. Govulncheck remains blocking rather than suppressing standard-library reports.

The deterministic container smoke test does not depend on public websites. The separate live-page workload in [BENCHMARK.md](BENCHMARK.md) measures RAM and external capture behavior; CI smoke checks are not performance measurements or native mobile UI tests. Keep runtime data, tool sessions, downloaded clients, build output and generated validation evidence out of commits, following [AGENTS.md](../AGENTS.md#development-workflow). Record check results and evidence limits in the PR; use ignored `reports/` or `artifacts/` directories for local outputs.

## Security analysis boundaries

CodeQL actions are SHA-pinned and run the bundled `security-extended` queries for
Go and JavaScript. `CODEQL_ACTION_DIFF_INFORMED_QUERIES: 'false'` disables automatic
PR diff filtering so the pre-merge gate evaluates the same complete source as
main. Both language jobs run on every PR in the `full` [scope](#validation-scope) and count
towards the aggregate `CI` check. The SARIF gate also rejects reports declaring an
incremental mode, even if they have no findings. The Go build forces compilation for extraction. JavaScript excludes test harnesses and compiled application bundles and upstream minified
vendor assets; the latter are covered by dependency scanning. Reports stay in
short-lived artifacts, without uploading databases or requiring code-scanning
write permissions. `check_sarif.py` makes unreviewed findings and absent/failed
analyses blocking checks before merging.

One reviewed false positive is accepted: `go/weak-sensitive-data-hashing` at the
API-key SHA256 verifier in `internal/server/authorization.go`. WebDAV transports
the server-generated 256-bit random key in the Basic password field; it is not a
human password. The exception matches the exact rule, source path and CodeQL line
fingerprint, plus SHA256 digests of the reviewed authentication and key-generation
source files. Any change to that context requires review before updating those
digests; other findings, locations or suppressions still fail. There is no blanket
rule exclusion or generated baseline. Existing API-key verifiers stay compatible.
Human passwords continue to use PBKDF2-SHA256 with 600,000 iterations; their
fixed-length outputs are compared directly in constant time.

The CI-only npm inventory under `tools/security/` pins Retire.js and Swagger UI.
The lockfile is audited, and `check_swagger_vendor.py` compares all five vendored
files with that exact installed package. Update the inventory and shipped files
together. Retire.js reads current advisory data and checks embedded libraries
that npm's top-level Swagger package metadata does not expose. `npm audit` also
checks the `frontend/`, `e2e/` and `tools/quality/` lockfiles, including Commitlint. High/critical
findings and scanner errors block; lower severities remain visible for review.
Renovate watches all four npm inventories.
Neither scanner tools nor their node_modules are embedded in the application.

Reproduce JavaScript SCA locally:

```sh
npm ci --prefix tools/security --ignore-scripts --no-audit --no-fund
npm audit --prefix tools/security --audit-level=high
npm audit --prefix frontend --audit-level=high
npm audit --prefix e2e --audit-level=high
npm audit --prefix tools/quality --audit-level=high
python3 scripts/check_swagger_vendor.py
tools/security/node_modules/.bin/retire --path internal/webui/static/api-docs/vendor --severity high
```

For local image SCA with Syft 1.55.0 and Grype 0.121.0, generate a CycloneDX JSON
SBOM with `syft pocketmark:ci -o cyclonedx-json=artifacts/image-sbom.json`, then run
`grype sbom:artifacts/image-sbom.json --fail-on high`. The release gate runs both
on each exact AMD64/ARM64 candidate digest. No version is published by these
local checks. SBOM generation is inventory evidence, not a signed attestation.

## Local pre-commit hooks

Install [pre-commit](https://pre-commit.com/#install), then enable the checked-in configuration:

```sh
pre-commit install
pre-commit run --all-files
```

Hooks run on staged files before each commit. The first run creates isolated hook environments; the Gitleaks hook builds its pinned engine using Go, without a separate global Gitleaks installation. Go and Node.js must be on PATH. Formatting hooks update files; review and stage their changes before retrying the commit.

| Hook | Reason |
| --- | --- |
| Large files (1 MiB for newly added files) | Catch accidental binaries and data exports. |
| Merge and case conflicts | Reject unresolved merges and paths that collide on macOS/Linux. |
| JSON, YAML and TOML syntax | Validate manifests, workflows and tooling configuration without reformatting them. |
| Final newline and trailing whitespace | Keep diffs readable; preserve Markdown hard line breaks. |
| Gofmt and JavaScript syntax | Go checks, compiled React/shadcn assets, frontend ESLint/formatting and extension syntax. |
| Gitleaks | Scan the staged diff for secrets with redacted output before they enter history. |

Full Go vet/race tests, extension tests, builds, actionlint and container tests stay outside the hooks to keep commits fast and avoid requiring Docker or release tools for every edit. Run the applicable local checks required by [AGENTS.md](../AGENTS.md#development-workflow); hooks complement local validation and CI rather than replacing them. Run `pre-commit autoupdate` deliberately and review version changes; Renovate's pre-commit manager is disabled because it reads the SHA-pinned `rev` as a version and proposes downgrades.

CI uses the [official Gitleaks action](https://github.com/gitleaks/gitleaks-action), pinned to a full commit SHA, with engine version 8.30.1. It selects the action's `workflow_dispatch` scan mode explicitly for every caller, scanning the complete checked-out history at the selected ref rather than the event's PR/push range. Comments, SARIF uploads and summaries are disabled; output remains redacted and repository permissions remain read-only. Personal-account repositories do not require a Gitleaks action license; organization-owned repositories require `GITLEAKS_LICENSE`.

## Dependency updates and PR titles

The [Renovate GitHub App](https://github.com/apps/renovate), installed on this repository only, reads `.github/renovate.json5`. It checks npm (`frontend/`, `e2e/`, `tools/security/`, `tools/quality/`), GitHub Actions, Go modules (including `tools/go/`), Docker images and the tool versions annotated with `# renovate: datasource=… depName=…` in workflows. Updates run on Mondays (Europe/Paris). Minor and patch updates share one PR per ecosystem, with at most two open per ecosystem; each major update is its own PR, uncapped. Titles are Renovate's own and always `chore(deps): …`, so they pass Commitlint and never trigger a release. Every Renovate PR carries the `dependencies` label; `minor`, `patch` and `major` mark the update types it contains (a grouped PR can carry both `minor` and `patch`; digest and pin updates get none), and `security` marks a vulnerability-alert fix. A Go minor update also carries `major` because it needs manual review. Keep Actions pinned to full SHAs and Docker images to digests (`compose.yaml` keeps the tag for deployments). Renovate raises the `go` directive and the Go builder image together. Review the pinned tools in `go tool` (`tools/go/`), `tools/quality/` and workflow inputs: a passing syntax check alone does not validate a Docker or toolchain update.

Every update waits seven days after publication (`minimumReleaseAge`), and each npm inventory sets `min-release-age=7` in `.npmrc` so transitive packages and lockfile maintenance obey the same delay. Security updates ignore the schedule and the delay. If npm refuses a fresh transitive security fix, add the package to `min-release-age-exclude` for that update.

Enable the repository's **Allow auto-merge** setting while retaining the active **Protect main** ruleset above. Renovate enables GitHub's native squash auto-merge on minor, patch, digest and lockfile PRs; GitHub merges them only when the required `CI` check passes on an up-to-date branch, and Renovate rebases those branches when they fall behind `main`. Major updates (including a new Go minor and security fixes needing a major bump) carry the `major` label, are never auto-merged, and wait for the owner to review and merge. Renovate rebases them only on conflict (`rebaseWhen: 'conflicted'`), so they do not rerun CI after every merge to `main`: before merging one, tick the rebase checkbox in its PR body and wait for CI. Keep the aggregate `CI` check required with strict branch updates and no bypass actors: the server-side ruleset, not Renovate, blocks failing PRs. Keep **Dependabot alerts** on, since Renovate reads them for security updates, and **Dependabot security updates** off. Minor and patch updates to Actions and to `tools/quality` (Release Please, expression tests) auto-merge like the rest once CI passes and the seven days elapse; accepted trade-off. The dedicated `renovate-config.yml` workflow validates `.github/renovate.json5` with a pinned `renovate-config-validator`, only when that file or the workflow changes. Quality checks that npm honours `min-release-age` (npm 11.10 or later); it is not a required check on its own.

Commitlint runs in Quality with the conventional configuration and a locked
CI-only dependency inventory under `tools/quality/`. PR titles reach the CLI via
a quoted environment variable and stdin, never as shell source. Default ignored
messages are disabled, so merge/revert/version-like titles still need the
Conventional Commit format. Subject casing allows proper names such as Go and
SQLite. Commitlint's other conventional defaults apply, including a 100-character
header limit. Only the title is checked because it becomes the squash commit;
intermediate commits are not checked. Dispatch, push and scheduled runs validate
source rather than PR metadata. Metadata edits rerun the full suite and title
validation together, within the PR's [scope](#validation-scope). For a future busy repository, consider an independent
required metadata check and `merge_group` support before enabling a merge queue.

## Reproduce locally

Requirements: Go as declared by `go.mod`, a C compiler, Node.js 24, Python 3, `make`, and Docker Compose for the container test.

```sh
npm ci --prefix tools/quality --ignore-scripts --no-audit --no-fund
printf '%s\n' 'ci: simplify checks' | tools/quality/node_modules/.bin/commitlint --strict
make check
make test
make test-extension
python3 -m unittest discover -s scripts -p 'test_*.py' -v
make build
make release-check
docker build -t pocketmark:ci .
npm ci --prefix e2e --ignore-scripts --no-audit --no-fund
./e2e/node_modules/.bin/playwright install --with-deps chromium
node e2e/selectors.mjs
node e2e/extension-selectors.mjs
python3 scripts/smoke_docker.py --image pocketmark:ci --browser
```

The browser dependency is pinned and locked under `e2e/`; it is test tooling only and is not copied into the application image. The browser runs on the CI runner, outside the server's 128 MiB container limit. Selector checks cover the web UI and extension at desktop and narrow viewport sizes in both themes; the separate container browser journey exercises the running server. The Web and extension job runs the complete browser journey against a compiled temporary server before release tagging. `python3 scripts/smoke_frontend.py --binary bin/pocketmark` reproduces that journey with disposable data. These Chromium checks do not qualify Firefox, Safari, native mobile clients or full accessibility.

### S3 storage for backup tests

Backup tests use three S3 targets:

- **httptest fixture** (`testS3` in `internal/server/backup_worker_test.go`): always runs, in CI too. It covers signing, retention and refusals, with uploads capped at 2 MiB.
- **Garage from the dev stack**: `make up` starts a single-node Garage (`dev-garage`) that bootstraps its own layout, access key and `pocketmark-dev` bucket. Its S3 API is published on the second port of the worktree's block (`s3:` line of `make up`). Data lives in tmpfs and `make up` recreates the container, so each stack starts with an empty bucket. The access key, secret and RPC secret are generated once per worktree in `.env.worktree` and removed by `make down`. The dev app receives this destination through `POCKETMARK_BACKUP_S3_*` (schedule left paused). `make test` exports the file's `POCKETMARK_TEST_S3_*` values, which enables the `TestGarage*` tests: real round trip, connection test, error diagnoses, retention deletion and multipart upload. Without a stack these tests skip; with `.env.worktree` present but the stack stopped they fail. Garage does not run in CI.
- **In-memory S3 (`tools/go/fakes3`, gofakes3)**: `scripts/smoke_frontend.py` builds and starts it for the browser journey. The journey configures the destination through the real form, checks a failed and a successful connection test, then backs up a custom library and checks the stored object. It accepts one generated access key ID and does not verify signatures. The Docker smoke has no such server and skips that journey.

Frontend and extension regressions run once in the Web and extension job on every `full` validation run. Selector Chromium checks run in ordinary source CI; the container journey runs during release, and ordinary source CI does not build containers.

The release expression regression checks use `@actions/expressions` only as a temporary CI/test tool; it is not an application or frontend dependency. They read the expression directly from the workflow and cover missing/empty PR outputs after a version PR is merged, ordinary opened PRs, and malformed output. Reproduce them locally with:

```sh
npm ci --prefix tools/quality --ignore-scripts --no-audit --no-fund
ACTIONS_EXPRESSIONS_PATH="$PWD/tools/quality/node_modules/@actions/expressions/dist/index.js" \
  node --test scripts/test_release_expressions.mjs
```

For local release packaging, see the [release rehearsal](RELEASE.md#rehearse-packaging-locally).

## Publish a version

[Version publication and recovery](RELEASE.md#publish-a-version).

## GHCR images

[Container build, qualification and recovery](RELEASE.md#ghcr-images).

### Development and publication flow

[Development and publication diagram](RELEASE.md#development-and-publication-flow).
