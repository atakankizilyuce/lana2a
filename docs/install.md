# Install LANA2A from a terminal

Use one of the following routes **per client**. Both use the same per-user identity. Installing both routes for the same client can start two servers.

| Route | What starts when you open a client |
| --- | --- |
| [Direct registration](#direct-registration) | The native executable at a fixed absolute path |
| [Marketplace plugin](#marketplace-plugin) | A local Node launcher that starts the same executable |

Use a desktop login with an unlocked OS keyring, a trusted private IPv4 LAN, and Node.js 22+ with npm. Use a trusted terminal directory and a trusted Node installation on PATH. On a new profile, review the proposed public alias and select your LAN adapter. The selection enables discovery on that network. Pairing and message review are separate steps.

The commands below execute source from the current GitHub `main` branch. **Review the source first.** For a reproducible install, use a reviewed checkout as described [below](#from-a-reviewed-checkout). There is no npm registry package or published binary required. Setup uses Go 1.26+ on PATH or prompts before downloading a temporary Go toolchain with a pinned checksum.

If your network requires a proxy, the temporary Go download honors `HTTPS_PROXY` and `NO_PROXY` on Node.js versions with [built-in proxy configuration](https://nodejs.org/docs/latest-v24.x/api/http.html#httpsetglobalproxyfromenvproxyenv), including 24.14.0 and later in the 24.x series. Set `NODE_USE_ENV_PROXY=0` to opt out for this download. On older runtimes, install Go 1.26+ locally and retry.

## Direct registration

Run one command, then open a fresh client session.

**Codex CLI**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main codex
```

**Claude Code**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main claude
```

This registers a user-scoped stdio MCP server. Check `codex mcp get lana2a` or `claude mcp list`. See [client-specific delivery and channel settings](clients.md) before enabling notifications.

## Marketplace plugin

Initialize the profile without adding a direct MCP entry. Run this once per computer.

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main profile
```

Then install the plugin with your client. The GitHub repository itself serves as the marketplace. These commands require Git and a client version supporting third-party plugins.

**Codex CLI**

```sh
codex plugin marketplace add atakankizilyuce/lana2a
codex plugin add lana2a@lana2a-local
codex mcp get lana2a
```

**Claude Code**

```sh
claude plugin install lana2a --marketplace atakankizilyuce/lana2a
claude plugin details lana2a@lana2a-local
```

Restart the client in a trusted project. Check `/mcp` and ask the agent to list LANA2A peers. Claude can defer the health check until you trust the folder. Keep project trust and approval prompts enabled.

- **Codex** needs the [local app-server daemon and queue support](clients.md#codex-cli) for automatic notifications.
- **Claude Code** requires a separate [custom channel opt-in](https://code.claude.com/docs/en/channels-reference). For this plugin the selector is `plugin:lana2a@lana2a-local`. If your organization allows development channels, inspect the plugin and run `claude --dangerously-load-development-channels plugin:lana2a@lana2a-local` to opt in for that session. This lets the plugin post notices to the model. Check the startup banner.

If notifications are unavailable, ask the agent to check `inbox`. See [pairing](../README.md#pair-two-computers) and [data handling](../SECURITY.md).

### From a reviewed checkout

From the root of a checkout you trust, run `node scripts/bootstrap.cjs profile`. Use `codex` or `claude` in place of `profile` for direct registration. For plugins, install the local copy instead of fetching a second revision.

```sh
# Codex CLI
codex plugin marketplace add .
codex plugin add lana2a@lana2a-local

# Claude Code
claude plugin install lana2a --marketplace ./
```

Keep the checkout available for local marketplace updates. The local marketplace commands were tested with Codex CLI 0.172.0-alpha.2 and Claude Code 2.1.358 on Linux. Use direct registration if your client lacks these commands.

### Startup and troubleshooting

Setup installs `~/.lana2a/bin/lana2a` on macOS and Linux or `%USERPROFILE%\.lana2a\bin\lana2a.exe` on Windows. You can invoke this file by its full path for profile commands such as `status` and `invite`.

Plugin startup uses Node on PATH with a fixed inline launcher. The launcher checks the installed path, preserves the project directory and starts `lana2a mcp codex` or `lana2a mcp claude` over stdio. It never downloads, builds or searches for a binary in the project. If you see an unsafe installation warning, check that the installation directories and executable are ordinary files or directories without symbolic links. On Unix they must belong to you and prohibit group and other writes. For a missing profile, run the profile setup again from your desktop login.

## Update and rollback

Normal client startup and LAN messaging make no update requests. The terminal installer builds the selected source revision, including any unreleased changes. Running it again can replace a stable version with a development build. To obtain the update commands on an older installation, first rerun the same setup route from a reviewed revision that contains them.

Run these commands using the installed executable described above. Substitute its full path if the directory is missing from PATH.

1. Run `lana2a version` and `lana2a update --check`. The check contacts the public GitHub Releases API for this repository. It makes no local changes and needs no account. If there is no stable release, wait for one to be published.
2. For installation, use an authenticated [GitHub CLI](https://cli.github.com/) version 2.70.0 or later. Install it in `/usr/local/bin`, `/usr/bin`, Homebrew’s `/opt/homebrew/bin` on macOS or `C:\Program Files\GitHub CLI` on Windows. Check `gh auth status` in your terminal. Keep credentials private.
3. Close all clients and launchers. Run `lana2a update`, check the proposed version and type `yes` to approve. Only a newer stable release for your platform can be installed. The updater verifies SHA-256, checks GitHub build attestations for both the manifest and archive against this repository’s release workflow and tag, and checks the archived version. It stops on verification errors.
4. Run `lana2a version` and restart the clients. Registration, profile, pairings and messages stay in place. Update marketplace plugin metadata through your client separately.

To undo a successful update, close the clients, run `lana2a rollback` and confirm. This swaps the current and previous executables offline after checking their local digests. It keeps one backup and does not roll back profile data. The local checksums detect damage and accidental changes. They cannot protect against someone with write access to both the binary and its marker.

Both operations require a managed installation with its original checksum marker. Avoid simultaneous setup and updates. If a power loss interrupts replacement or a marker is missing or mismatched, stop using the affected executable. Restore from a verified backup or reinstall from a reviewed checkout into a clean binary directory. Keep the profile and OS keyring intact.

## Remove a registration

Close active sessions, then use the matching commands. Your identity, pairings, files and installed executable remain on disk.

| Route | Codex CLI | Claude Code |
| --- | --- | --- |
| Direct | `codex mcp remove lana2a` | `claude mcp remove lana2a --scope user` |
| Plugin | `codex plugin remove lana2a@lana2a-local` | `claude plugin uninstall lana2a@lana2a-local` |
| Marketplace, after plugin removal | `codex plugin marketplace remove lana2a-local` | `claude plugin marketplace remove lana2a-local` |

## Verify a future binary release

For a published [GitHub release](https://github.com/atakankizilyuce/lana2a/releases), download the archive for your OS and architecture together with `SHA256SUMS`. Before extraction, compare its SHA-256 digest with the matching line and verify its build provenance with a [recent GitHub CLI](https://cli.github.com/manual/gh_attestation_verify). Replace `ARCHIVE` with the filename and `TAG` with the complete release tag including the leading `v`.

```sh
gh attestation verify ARCHIVE --repo atakankizilyuce/lana2a --signer-workflow atakankizilyuce/lana2a/.github/workflows/release.yml --source-ref refs/tags/TAG
```

Stop if either check fails. The source setup above runs a local build and does not use release archives.
