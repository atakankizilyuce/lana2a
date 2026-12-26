# SonarQube Cloud

The repository uses CI-based analysis so the scanner can import Go coverage. Use a SonarQube Cloud project bound to this GitHub repository. An organization administrator must grant the SonarQube Cloud GitHub App access to this repository. Disable automatic analysis for the project before starting CI analysis.

1. The [project settings](../sonar-project.properties) identify [atakankizilyuce_lana2a](https://sonarcloud.io/project/overview?id=atakankizilyuce_lana2a) in organization `atakankizilyuce`. These public identifiers require no GitHub variables. Fork maintainers should change both values and the repository guard before enabling analysis.
2. Create a project-scoped analysis token where supported, with only Execute Analysis permission. In [GitHub Actions secrets](https://github.com/atakankizilyuce/lana2a/settings/secrets/actions), add it as a repository secret named `SONAR_TOKEN`. Never put it in a workflow, issue or shell argument.
3. EU is the default region. Only for another region, set `SONAR_REGION` to `us` or `au` in [GitHub Actions variables](https://github.com/atakankizilyuce/lana2a/settings/variables/actions).
4. The organization restricts branch results to `main`. Run branch analysis on pushes to `main` and manual runs from `main`. Same-repository pull requests targeting `main` use pull request analysis. The standard CI suite also runs on each `feature/` and `fix/` push. The first push to `main` establishes the default branch baseline. Confirm the branch baseline and coverage in SonarQube Cloud before enforcing the check. Verify that your plan supports pull request analysis.
5. Use the quality gate with your branch rules after confirming setup. The scanner waits for the result and fails the job on a failed gate. For the EU project, a read-only step also prints public gate conditions and up to 100 open issue and hotspot locations on failure. It uses no token and cannot override the scanner result. The workflow skips fork and Dependabot pull requests, and fails early if the analysis token is missing. Review untrusted changes before running workflows with secrets. Avoid pull_request_target for building external code.

The coverage command runs real UDP multicast and mTLS integration tests on Docker's internal network. Tests run without the scanner credential. Only the credential validation and scanner steps receive the token. Scan sources include code and build files. Runtime profiles and messages are outside the checkout.

### Git object format

On SHA-256 checkouts the scanner's bundled JGit reader misinterprets index entries during file discovery. The workflow skips the scanner's SCM and Git ignore lookups for this format only. It still passes the exact commit ID and uses the explicit source, test and coverage paths in `sonar-project.properties`. Git blame, automatic issue assignment and changed-line detection may be unavailable. Recheck this workaround after scanner upgrades. Keep the quality gate enabled.

### Reproducible Go coverage

The Sonar workflow runs the same Go 1.26 patch series as native CI. It mounts the Linux runner's Go installation read-only inside the isolated Compose test service. The regular Docker job still tests the toolchain supplied by the pinned builder image. To reproduce the coverage job on Linux with Go 1.26 installed, run these commands from the repository root.

```sh
docker compose build test
docker compose run --rm -T -v "$(go env GOROOT):/usr/local/go:ro" test sh -ec '
  go version >&2
  go test -count=1 -coverpkg=./... -covermode=atomic -coverprofile=/tmp/coverage.out ./... >&2
  go tool cover -func=/tmp/coverage.out >&2
  cat /tmp/coverage.out
' > coverage.out
```

Go reports covered **statements**. SonarQube imports **line ranges** from the profile. The Go 1.27 toolchain changed the start and end positions emitted for many blocks. For example, on commit `962a963` the first block of `cmd/lana2a/main.go` spans `43.13,46.46` with Go 1.26.12 and `44.2,46.46` with Go 1.27.5. Changing the builder alone moved SonarCloud coverage from [84.2%](https://github.com/atakankizilyuce/lana2a/actions/runs/51964839913) to [77.1%](https://github.com/atakankizilyuce/lana2a/actions/runs/51969939100) while both Go runs reported about 83% statement coverage. See [issue #8](https://github.com/atakankizilyuce/lana2a/issues/8).

When upgrading the Go minor version, compare both profiles on identical source, review uncovered lines and upgrade the native and coverage toolchains together. Use the main branch summary for overall coverage. PR gates evaluate new code only.
