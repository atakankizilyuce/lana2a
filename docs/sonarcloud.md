# SonarQube Cloud

The repository uses CI-based analysis so the scanner can import Go coverage. Use a SonarQube Cloud project bound to this GitHub repository. An organization administrator must grant the SonarQube Cloud GitHub App access to this repository. Disable automatic analysis for the project before starting CI analysis.

1. Copy the exact organization key and project key from the project information page. The project display name can differ from its key.
2. Create a project-scoped analysis token where supported, with only Execute Analysis permission. In [GitHub Actions secrets](https://github.com/atakankizilyuce/lana2a/settings/secrets/actions), add it as a repository secret named `SONAR_TOKEN`. Never put it in a workflow, issue or shell argument.
3. In [GitHub Actions variables](https://github.com/atakankizilyuce/lana2a/settings/variables/actions), set `SONAR_ORGANIZATION` and `SONAR_PROJECT_KEY`. EU is the default region. For another region set `SONAR_REGION` to `us` or `au`.
4. The initial push to main with this workflow scans the default branch. For a later setup, run **SonarQube Cloud** manually on main. Confirm the branch baseline and coverage in SonarQube Cloud before enforcing the check. Verify that your plan supports pull request analysis.
5. Use the quality gate with your branch rules after confirming setup. The scanner waits for the result and fails the job on a failed gate. The job skips when either identifier is absent, and never passes repository secrets to a fork PR or a Dependabot PR. Review untrusted changes before running workflows with secrets. Avoid pull_request_target for building external code.

The coverage command runs real UDP multicast and mTLS integration tests on Docker's internal network. Tests run without the scanner credential. Only the credential validation and scanner steps receive the token. Scan sources include code and build files. Runtime profiles and messages are outside the checkout.
