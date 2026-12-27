# Contributing to LANA2A

## From issue to merge

1. Find an existing [issue](https://github.com/atakankizilyuce/lana2a/issues) here or open one before starting. Describe the need and how to verify the fix. For security concerns, follow [private disclosure](SECURITY.md).
2. Start from the latest `main`. Use `git switch -c fix/<topic>` for corrections or `git switch -c feature/<topic>` for enhancements. Pick the matching prefix for documentation and tooling too.
3. Add tests, run the [local checks](#local-checks) and commit the focused change. Open a pull request to `main` and include your verification results.
4. Put `Fixes #123` or `Closes #123` on its own line in the PR description, replacing 123 with the issue number. It must identify an issue in this repository created before the pull request. A PR number, a bare mention or a cross-repository reference does not qualify.
5. Wait for passing checks and review. If the issue reference is wrong, edit the description to rerun the policy check on the same commit. Merge the reviewed PR and confirm GitHub closed the issue.

Only official Dependabot update PRs from this repository are exempt from the branch and issue checks. Outside contributions, including Dependabot updates, need the repository owner's approval on the current commit. A new commit requires a fresh review. Maintainers should restrict creation of `v*` tags to release maintainers.

### Repository settings for the owner

From a reviewed checkout of upstream `main`, use Node.js 22+ and GitHub CLI authenticated as the repository administrator. Preview the changes with `node scripts/configure-repo.cjs`. Run `node scripts/configure-repo.cjs --apply` to create the three rulesets, link the project site and add discovery topics. The script targets only `atakankizilyuce/lana2a`. It preserves existing topics and stops if an existing homepage or named ruleset conflicts. A partial run can be retried.

The workflow and CODEOWNERS file alone do not enforce merge restrictions. After applying the settings, check **Settings → Rules → Rulesets** and run `gh api repos/atakankizilyuce/lana2a/rules/branches/main`.

- **Main branch checks** blocks direct pushes, force pushes and branch deletion. PRs must be current, have resolved discussions and pass the required checks, including **Owner review**. The Sonar scan skips forks and Dependabot because they lack repository secrets.
- **Main code owner approval** requires a code owner review. For your own PR from this repository, use the administrator bypass for this review rule only after all mandatory checks pass. For an outside PR, review the latest commit and approve it normally. Never bypass review on outside contributions.
- **Main CodeQL checks** requires both GitHub Actions jobs (`Analyze (go)` and `Analyze (javascript-typescript)`) and the `CodeQL` result from GitHub Advanced Security. This rule has no bypass. Keep these names in sync with the workflow.

### CodeQL

To add only the CodeQL requirement to an existing installation, import [main-codeql.json](.github/rulesets/main-codeql.json) under **Settings → Rules → Rulesets → New ruleset → Import a ruleset**. Confirm that all three checks appear as required on a pull request to `main`. The existing branch and review rules stay in place.

[CodeQL](.github/workflows/codeql.yml) analyzes Go and JavaScript on pull requests, pushes to `main` and Wednesdays at 05:37 UTC. To rerun it manually, open **Actions → CodeQL → Run workflow**. This workflow uses GitHub's advanced setup. Leave default setup disabled to avoid conflicting uploads.

Check both language jobs in the PR's **Checks** tab. A successful upload means the analysis ran. Review alerts separately under **Security → Code scanning** and follow the [private disclosure policy](SECURITY.md) for sensitive findings.

## Language

Use English for branch names, commits, pull requests, code comments, variables, function names, tests, configuration, workflow steps and user-facing messages. The English README is the primary guide. Keep translated guides in dedicated files such as `README.tr.md`. Preserve all command names, identifiers, paths and quoted program output in translations.

## Local checks

Install the latest Go 1.26 patch. Run these from the repository root.

```sh
make check test
make race
make build
./bin/lana2a version
```

Run `bash scripts/check-vulnerabilities.sh` from the repository root to reproduce the CI check against the Go vulnerability database. It scans all packages on the host, then the CLI for every target in `scripts/release-targets.sh` with cgo disabled. A reachable advisory or scanner error stops the check.

For installer or plugin changes, run `node --test scripts/bootstrap.test.cjs scripts/plugins.test.cjs` with Node 22+ and Go. Regenerate both client manifests with `node plugins/lana2a/launcher.cjs` after editing the shared launcher. Keep the setup package version aligned with `VERSION`.

The race detector requires a compatible C compiler. Without Make, run `go mod tidy -diff`, `go mod verify`, `go vet ./...`, `go test ./...` and `go build ./cmd/lana2a`. Use `gofmt` on changed Go files. Add regression coverage and run the relevant clients before changing consent or routing behavior.

### Containers

Docker Compose v2 can run the Go tests and smoke-test the packaged Linux CLI. The build downloads modules and verifies them against `go.sum`. The test runner uses an internal Docker bridge to exercise peer discovery and messaging with synthetic identities on eth0. The CLI image has networking disabled. Neither service receives host credentials, published ports or Internet access.

```sh
docker compose run --rm --build test
docker compose run --rm --build cli version
```

Keep the desktop integration native so it can access the local OS keyring and the running CLI session. Never mount a live profile or a container engine socket for a test. On networks using an HTTPS inspection proxy, supply your trusted PEM bundle to the Docker build as a BuildKit secret, for example `docker build --secret id=go_ca,src=/path/to/ca-bundle.pem --target test -t lana2a-test .`, then run `docker run --rm --network none lana2a-test`.

## Release procedure

1. In a reviewed `feature/release-<version>` pull request, update `VERSION` without a leading v and add a dated `## [vX.Y.Z]` section to `CHANGELOG.md`. Follow [Semantic Versioning](https://semver.org/). Prereleases may end in `-alpha.N`, `-beta.N` or `-rc.N`, starting at 1. Record migrations or incompatible protocol changes.
2. From a clean Linux checkout with Bash, Go, Git, tar, zip and sha256sum, run `make package`. It requires a new `dist/v<version>` directory. Inspect the six archives for Linux, macOS and Windows on amd64 and arm64, the embedded commit, version, license notices and checksum manifest.
3. After merging and verifying CI on `main`, create and push an annotated tag for that exact commit only.

   ```sh
   tag="v$(cat VERSION)"
   git tag -a "$tag" -m "LANA2A $tag"
   git push origin "refs/tags/$tag"
   ```

4. The tag workflow reruns native tests, race detection, vulnerability checks and Docker smoke tests. It checks ancestry and version, builds the six archives and generates GitHub provenance attestations. Only the final job can create a draft GitHub release. No image or package is published automatically.
5. Before publishing, review the generated notes, including known platform constraints. Download all assets to an empty directory. Run `sha256sum -c SHA256SUMS` and `gh attestation verify <archive> --repo atakankizilyuce/lana2a` for each archive. Test installs on representative machines. Check discovery, pairing, an idle incoming request, refusal, reply approval, file rejection and offline expiry using test data. Confirm that alpha, beta and RC drafts remain marked as prereleases. Publish manually only after these checks pass.
6. If a published build fails, warn users, recommend the last known good version and ship a new patch through the same process. Never overwrite published artifacts or move existing tags.

## Parallel development

Give each parallel task a separate worktree and branch. For example, from the integration checkout, create two environments from the same commit.

```sh
git worktree add -b feature/discovery ../lana2a-discovery HEAD
git worktree add -b fix/consent ../lana2a-consent HEAD
```

Test and commit in each worktree. Merge the topic branches with `git merge --no-ff` on the integration branch, then repeat the full checks before opening the PR.

For [SonarQube Cloud](docs/sonarcloud.md), configure the repository analysis secret. To measure coverage locally on an isolated private test adapter, set `LANA2A_TEST_INTERFACE` to its name and run `go test -coverpkg=./... -covermode=atomic -coverprofile=coverage.out ./...` followed by `go tool cover -func=coverage.out`. The opt-in tests broadcast synthetic identities. To check a compatible installed Codex daemon with an isolated temporary profile and no model credentials, run `LANA2A_CODEX_SMOKE=1 go test -count=1 -run '^TestCodexSmoke$' ./internal/bridge` in a POSIX shell.

To verify pairing, consent, notifications, offline delivery and revocation through two real Codex CLI processes without cloud credentials, run the [two-peer lab](https://github.com/atakankizilyuce/lana2a/blob/main/tests/codex/README.md).
