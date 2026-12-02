# Contributor workflow

## Development and merge policy

Use short-lived branches from current `main`, one focused PR per change, and a Conventional Commit title such as `fix(api): reject invalid tokens`. Avoid long-lived `develop` or release branches for this single-maintainer project. [GitHub Actions](#github-actions) repeats the local checks on every pull request and publishes releases; run the local checks below before pushing.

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
   no conflict markers remain. Conflict resolutions and subsequent changes require
   renewed subagent review and applicable local checks before pushing.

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

## GitHub Actions

| Workflow | Trigger | Purpose |
| --- | --- | --- |
| [ci.yml](../.github/workflows/ci.yml) | pull request, push to `main` | Per-component checks, Go tests on PostgreSQL 18, container image build and scan, browser journey. |
| [pr-title.yml](../.github/workflows/pr-title.yml) | pull request | Conventional Commit title for the squash commit. |
| [security.yml](../.github/workflows/security.yml) | push to `main`, weekly | CodeQL (Go, JavaScript, workflows), `govulncheck`, image scan reported to code scanning. |
| [release.yml](../.github/workflows/release.yml) | push to `main` | release-please pull request; merging it tags the version and publishes the image and extension package. |

`ci.yml` skips the jobs of components a change does not touch. In branch protection, require its final `CI` job (it fails when any job fails and accepts skipped ones) and `Conventional Commit title`. Jobs call the same Make targets as the local checks. Actions are pinned by commit SHA and each job declares its own minimal permissions; `actionlint` and `zizmor` check the workflows themselves.

`golangci-lint` (default linters, [.golangci.yml](../.golangci.yml)) reports only issues introduced by a change. The existing code still has findings; run `golangci-lint run ./...` to list them.

### Releases

[release-please](https://github.com/googleapis/release-please) derives the next version and `CHANGELOG.md` from Conventional Commit titles on `main` (`fix` patch, `feat` minor, `!` major) and keeps one release pull request up to date. The same version is written to `extension/manifest.json`. Merging that pull request creates the `vX.Y.Z` tag and GitHub release, then:

- builds the `linux/amd64` and `linux/arm64` image, refuses fixable high or critical vulnerabilities, and pushes `ghcr.io/theopoc/pocketmark` tagged `X.Y.Z`, `X.Y` and `latest` with provenance and SBOM attestations;
- attaches `pocketmark-extension-X.Y.Z.zip` and its SHA-256 to the release.

Pull requests opened with the workflow token do not start `ci.yml`. Store a fine-grained token (contents, issues and pull requests: write) as the `RELEASE_PLEASE_TOKEN` secret so the release pull request is checked. Without it the workflow falls back to the workflow token, and once `CI` is required the release pull request cannot merge until it is closed and reopened by hand.

### Dependency updates

[renovate.json](../renovate.json) configures the Renovate app: weekly on Monday morning, versions at least seven days old (security fixes immediately, except npm packages, where `.npmrc` enforces the same seven days), a dependency dashboard issue, and grouped updates for the Go toolchain, Node.js, frontend, browser tooling and actions. Minor and patch updates of development dependencies and actions, and digest updates, merge automatically once `CI` passes; this needs auto-merge enabled and `CI` required on `main`. Runtime dependencies, the Go toolchain and the image base use `fix(deps)` and produce a release. Compose images and the `apk` constraints in the Dockerfile are updated by hand.

## Local preflight and failure records

Run `make preflight` when preparing validation or diagnosing an environment failure. It reports the configured tools, cache and temporary storage, loopback access and installed frontend/browser prerequisites. Run the applicable checks after resolving any missing prerequisite. The four local Make targets remain the delivery gates.

When a check fails, record one short entry in the PR validation section, or in ignored `reports/` for a local investigation. Include the revision and base, stage and host, brief error signature, expected and observed result, comparison on the unchanged base (or “untested”), disposition and next action. Use the first failing operation as well as the final exit. Distinguish a blocked environment, an expected probe result and a failed behavior assertion. Keep transcripts, request content and credentials out of the entry.

Example: `revision <head>, base <base> | Chromium on macOS | selection-count-timeout | expected one selected and reader closed, observed zero | reproduced on base | open | check native modifier`.

Review the next ten changes that exercise these checks. Count recurring signatures and how many failures could be classified from the first run. Use those counts to decide which recipes need improvement.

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
| JSON, YAML and TOML syntax | Validate manifests and tooling configuration without reformatting them. |
| Final newline and trailing whitespace | Keep diffs readable; preserve Markdown hard line breaks. |
| Gofmt and JavaScript syntax | Go checks, compiled React/shadcn assets, frontend ESLint/formatting and extension syntax. |
| Gitleaks | Scan the staged diff for secrets with redacted output before they enter history. |

Full Go vet/race tests, extension tests and builds stay outside the hooks to keep commits fast. Run the applicable local checks required by [AGENTS.md](../AGENTS.md#development-workflow); hooks complement them rather than replacing them. Run `pre-commit autoupdate` deliberately and review version changes.

## Browser checks

The browser dependency is pinned and locked under `e2e/`; it is test tooling only and is not copied into the application image.

```sh
make build
npm ci --prefix e2e --ignore-scripts --no-audit --no-fund
./e2e/node_modules/.bin/playwright install --with-deps chromium
node e2e/selectors.mjs
node e2e/extension-selectors.mjs
python3 -m unittest discover -s scripts -p 'test_*.py' -v
python3 scripts/smoke_frontend.py --binary bin/pocketmark
```

Selector checks cover the web UI and extension at desktop and narrow viewport sizes in both themes. `smoke_frontend.py` runs the complete browser journey against a compiled temporary server with disposable data. These Chromium checks do not qualify Firefox, Safari, native mobile clients or full accessibility.

### S3 storage for backup tests

Backup tests use three S3 targets:

- **httptest fixture** (`testS3` in `internal/server/backup_worker_test.go`): always runs. It covers signing, retention and refusals, with uploads capped at 2 MiB.
- **Garage from the dev stack**: `make up` starts a single-node Garage (`dev-garage`) that bootstraps its own layout, access key and `pocketmark-dev` bucket. Its S3 API is published on the second port of the worktree's block (`s3:` line of `make up`). Data lives in tmpfs and `make up` recreates the container, so each stack starts with an empty bucket. The access key, secret and RPC secret are generated once per worktree in `.env.worktree` and removed by `make down`. The dev app receives this destination through `POCKETMARK_BACKUP_S3_*` (schedule left paused). `make test` exports the file's `POCKETMARK_TEST_S3_*` values, which enables the `TestGarage*` tests: real round trip, connection test, error diagnoses, retention deletion and multipart upload. Without a stack these tests skip; with `.env.worktree` present but the stack stopped they fail.
- **In-memory S3 (`tools/go/fakes3`, gofakes3)**: `scripts/smoke_frontend.py` builds and starts it for the browser journey. The journey configures the destination through the real form, checks a failed and a successful connection test, then backs up a custom library and checks the stored object. It accepts one generated access key ID and does not verify signatures.
