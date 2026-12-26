# Working on LANA2A

- Use English for code, identifiers, comments, branch names, commits, pull requests, logs, CLI messages and technical documentation. Localize only dedicated translations and language selectors. Keep commands, paths and identifiers unchanged in translations.
- Start with an existing issue in this repository or open one before creating the branch. Use `fix/<topic>` for corrections and `feature/<topic>` for enhancements. Start from the latest `main`.
- After testing, open a pull request to `main`. Put a closing reference such as `Fixes #123` on its own line in the description. Replace 123 with the actual issue number. Wait for passing checks and review before merging.
- Give each parallel agent a separate Git worktree and branch, starting from the same agreed base. Do not switch branches or stage files in another agent's worktree.
- Run focused tests on the topic branch and commit only the assigned changes. Report the branch, commit, commands and any gaps in runtime coverage.
- Merge completed branches into a dedicated integration branch using the appropriate prefix. Run the full suite again on that combined tree. Resolve conflicts there and preserve each topic's commits.
- Follow [CONTRIBUTING.md](CONTRIBUTING.md) for verification and release steps. Keep publication separate from development. Never store credentials, real device invitations or conversation data in the repository.
