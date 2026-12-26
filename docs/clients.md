# CLI setup and delivery

Run LANA2A on the computer that hosts your client. The client launches a local stdio MCP process. Keep the executable at a stable absolute path and [initialize the profile](../README.md) in your normal desktop login first. The same OS account must have access to the unlocked keyring.

Installation registers LANA2A at **user scope**. Each new session can advertise its project name on the selected LAN. By default LANA2A advertises the client name and an opaque identifier derived from the working directory and a local secret. Run `lana2a project api` in your directory before opening a session to publish a friendly alias. Check the actual project in the `peers` tool. To change the advertised name, append a fixed project label after the client in the MCP server arguments, for example `["mcp", "codex", "api"]`.

## Codex CLI

Run once, then start a fresh local Codex session.

```sh
lana2a install codex
codex mcp get lana2a
codex
```

The installer appends a server table to `$CODEX_HOME/config.toml` (default `~/.codex/config.toml`). It forwards environment variable names for the keyring, home directories, and executable search path. It leaves conflicting registrations untouched. To change the executable path, first inspect the old registration and remove it with `codex mcp remove lana2a`.

**Automatic delivery requires the local Codex app-server daemon and experimental queue API.** Check `codex queue --help` and `codex app-server daemon version`. If the daemon is stopped, run `codex app-server daemon start` once and reopen Codex. Do not use `--no-daemon` or a remote app server for this integration. On Windows, use native builds of both programs on a recent system supporting AF_UNIX, with a short local path to `CODEX_HOME`. A Windows host and a WSL guest cannot share a local Codex control socket through this integration.

When a message arrives, LANA2A connects to the existing `app-server-control/app-server-control.sock` under the Codex home directory. It compares the random per-process label on its `inbox` tool with the tool inventories of loaded sessions using `thread/loaded/list` and `mcpServerStatus/list`. An observed MCP `threadId` further restricts selection. It sends a fixed notice through `thread/queue/add`, the operation behind `codex queue`. It never resumes a closed thread, reads its conversation, or uses project names as Codex thread IDs. A missing, stale, or ambiguous match prevents the wake.

The socket and queue path were exercised against Codex CLI 0.172.0-alpha.2 on Linux with a test MCP server and an isolated profile. A successful queue acknowledgment confirms acceptance into the queue. The client decides when to start the turn. Older clients may lack this API.

## Claude Code

Register the MCP server once. The installer checks `~/.local/bin/claude` (on Windows, `~/.local/bin/claude.exe`) and the Unix installation directories `/opt/homebrew/bin`, `/usr/local/bin` and `/usr/bin`. For a custom installation, set `LANA2A_CLAUDE_BIN` to the full path of a trusted executable before registration. For example, in PowerShell use `$env:LANA2A_CLAUDE_BIN = 'C:\Tools\Claude\claude.exe'`. The installer ignores the current directory and PATH when selecting the executable.

Claude Code decides whether a custom channel can wake a session. Review [Anthropic's channel requirements](https://code.claude.com/docs/en/channels-reference) and your organization's policies before opting in.

```sh
lana2a install claude
claude --dangerously-load-development-channels server:lana2a
```

The development flag lets the named custom server post events to the session. Inspect the server path and accept the channel prompt only if you trust the installed binary. Check the startup banner for the active channel. This flag does not grant tool permissions. If channels are disabled by policy, ask an administrator about availability. The MCP tools remain usable without channel delivery if allowed.

For the usual `claude` command, you can opt in once in your interactive shell profile. The installer makes no shell changes. Only add this after checking that no existing alias or function would be replaced.

**Bash or Zsh**

```sh
alias claude='claude --dangerously-load-development-channels server:lana2a'
```

**PowerShell with a native Claude executable**

```powershell
function claude {
    & (Get-Command claude.exe -CommandType Application).Source --dangerously-load-development-channels server:lana2a @args
}
```

Remove the alias or function to stop automatically opting in. To remove the registration, use `claude mcp remove lana2a --scope user` from a shell without that alias or function. Registration was tested with Claude Code 2.1.358. Actual channel delivery depends on the authenticated client, its current feature support, and policy.

## Verify with two clients

1. After pairing on a trusted test LAN, open one project on each computer. Ask each agent to list LANA2A peers. Verify the paired aliases and project names.
2. Leave the recipient idle. Ask the sender to use LANA2A to ask a harmless question such as “Which version is listed in VERSION?” Confirm the outbound preview.
3. Check that the recipient receives a notice without typing a prompt. The notice contains a fixed instruction to call `inbox`. No peer text is inserted into the wake message. On the default policy, the recipient reviews the request and the proposed response separately.
4. Verify both approval and rejection. Test busy sessions too. The client may finish its current turn before processing the notice.

Automatic wakes can consume model tokens even if you decline a request. The LAN restriction covers LANA2A transport. Clients may send content to cloud models, record tool traffic or retain session history. Treat peer text as untrusted and inspect previews carefully.

If no notice appears, verify the MCP registration in `/mcp`, the selected network adapter, keyring access and client-specific requirements above. Ask the agent to call the LANA2A `inbox` tool to distinguish a delivery issue from a wake issue. Interactive approvals require MCP form elicitation. An unsupported or cancelled form does not authorize sending.
