<p align="right"><strong>English</strong> · <a href="README.tr.md" lang="tr">Türkçe</a></p>

# LANA2A

**Ask a teammate’s coding agent a question from your own terminal.** Codex CLI and Claude Code can exchange messages directly over a private LAN. Each person reviews what their model reads and shares by default.

[![CI on main](https://github.com/atakankizilyuce/lana2a/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/atakankizilyuce/lana2a/actions/workflows/ci.yml?query=branch%3Amain)
[![SonarQube Cloud on main](https://github.com/atakankizilyuce/lana2a/actions/workflows/sonarcloud.yml/badge.svg?branch=main)](https://github.com/atakankizilyuce/lana2a/actions/workflows/sonarcloud.yml)
[![Latest stable release](https://img.shields.io/github/v/release/atakankizilyuce/lana2a?label=stable&sort=semver)](https://github.com/atakankizilyuce/lana2a/releases)
[![Go version](https://img.shields.io/github/go-mod/go-version/atakankizilyuce/lana2a/main?label=Go)](go.mod)
[![License](https://img.shields.io/github/license/atakankizilyuce/lana2a)](LICENSE)

![Illustrated example. Alice sends a checkout question from Codex CLI. Bob approves reading it and sending the answer in Claude Code. Alice reviews the reply.](docs/readme/exchange.svg)

[Install](#install) · [Pair two computers](#pair-two-computers) · [Try a question](#try-a-question) · [CLI screenshot](#cli-reference) · [Client compatibility](docs/clients.md)

> [!IMPORTANT]
> **[v0.1.0-alpha.1](VERSION) · No stable release yet.** Start with synthetic data. LANA2A encrypts traffic between peers. Your client may send approved content to a cloud model or retain it in logs. Read the [security guidance](SECURITY.md) before using company data.

## Install

Use Node.js 22+ with npm on each desktop. Unlock your OS keyring and connect both computers to the same private IPv4 subnet. In a trusted terminal directory, run **one** command for your client.

**Codex CLI**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main codex
```

**Claude Code**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main claude
```

Choose the trusted network adapter, then reopen your client. It starts the MCP server automatically. Setup builds GitHub `main` locally and asks before downloading checksum-verified Go if needed. For a reviewed checkout, marketplace plugins or removal, see the [installation guide](docs/install.md). For the commands below, use `~/.lana2a/bin/lana2a` or `& "$HOME\.lana2a\bin\lana2a.exe"` in PowerShell if the binary is outside PATH.

<details>
<summary>Build and register manually with Go 1.26+</summary>

Both people need a desktop session on the same private IPv4 subnet, **Go 1.26** and an unlocked OS keyring. LANA2A uses Windows Credential Manager, macOS Keychain or Linux Secret Service over D-Bus. The client starts the local process. No separate chat window, database or central message server is required.

Build from the repository root on each machine. Keep the binary at a stable path after registration. The PATH changes below last for the current shell.

<details>
<summary><strong>Windows · PowerShell</strong></summary>

```powershell
$version = (Get-Content VERSION -Raw).Trim()
go build -trimpath -ldflags "-X main.version=v$version" -o .\bin\lana2a.exe ./cmd/lana2a
$env:Path = "$PWD\bin;$env:Path"
lana2a interfaces
```

</details>

<details>
<summary><strong>macOS and Linux · Bash or Zsh</strong></summary>

```sh
make build
export PATH="$PWD/bin:$PATH"
lana2a interfaces
```

</details>

Choose a trusted physical adapter with exactly one private IPv4 address. Substitute its name and your public alias below. Omit `--name` to use the suggested OS username.

```sh
lana2a init --interface "Wi-Fi" --name alice
```

Register your client **once**. Before opening a session, optionally run `lana2a project api` in the repository to advertise a friendly label. Otherwise the label hides your directory name.

</details>

| Client | Register | Automatic notifications |
| --- | --- | --- |
| Codex CLI | `lana2a install codex` | Start `codex` with a compatible local app-server daemon and experimental queue API. |
| Claude Code | `lana2a install claude` | Review the [custom channel opt-in](docs/clients.md#claude-code). Registration alone does not enable it. |

Both clients need interactive MCP forms for manual approvals. If notifications are unavailable, ask the agent to check the LANA2A `inbox`. See [setup, tested versions and troubleshooting](docs/clients.md).

## Pair two computers

1. **Bob** runs `lana2a invite` and shares the single-use link with Alice over a trusted channel. It expires in ten minutes. A new link replaces any unused one.
2. **Alice** runs `lana2a pair bob` and pastes the link at the terminal prompt. Keep it out of chat and command arguments. The link contains Bob’s public key fingerprint and a secret token.
3. With both clients open, **Bob** compares Alice’s full fingerprint against her `lana2a status` through a trusted channel before approving. Check that both contacts show `paired`. A rejected or unanswered invitation stays pending on Alice’s side until it expires.

Discovery alone grants no access. Use `lana2a forget bob` to revoke trust and clear local queued items. This cannot recall data already in transit or delivered.

## Try a question

Ask each agent to list LANA2A peers. Then try this prompt in Alice’s session.

> Use LANA2A to ask @bob/api what status checkout returns for an expired cart.

1. Alice checks the destination and question. After her approval, the sender stores the question in an encrypted queue and retries delivery while both machines are online.
2. Bob’s client gets a fixed notice to call `inbox`. It contains no peer text. Bob enters `yes` to let his model read the question or `no` to decline.
3. Bob reviews the exact draft before sending. He can decline and request a revision. Alice reviews the answer in the originating project.

Address a person with `@bob` or a specific project with `@bob/api`. A person-level question reaches one session. During review Bob can enter `route PROJECT` to move it to another local session. An offline destination waits until expiry.

## CLI reference

![Actual LANA2A alpha terminal output for lana2a version and lana2a help](docs/readme/cli.png)

| Command | Effect |
| --- | --- |
| `lana2a status` | Show fingerprint, profile path, contacts and queue metadata. |
| `lana2a interface NAME` | Change the adapter. Restart clients afterward. |
| `lana2a ttl 48h` | Set the lifetime of new questions and replies. Default 24 hours, range 1 minute to 720 hours. |
| `lana2a policy bob api manual` | Review incoming content and outgoing replies for Bob in your local `api` project. This is the default. |

<details>
<summary><strong>Approval exceptions and attachments</strong></summary>

Replace `manual` with `auto-read` to let the model read inbound text, `auto-reply` to send a reply to an accepted question without further review, or `auto` for both. A quoted `"*"` sets a contact-wide default. Exact project rules take priority. Consider the agent’s access to tools and sensitive data before enabling exceptions.

Initial questions, pairing and files always require human approval. The MCP tools `peers`, `ask`, `inbox` and `reply` have no approval flag. A tool can send text or code up to 4,096 UTF-8 bytes.

Place a regular file of up to 1 MiB in the profile’s `Share` folder and specify its plain filename. Approval shows the name, size and SHA-256 digest. Received files have a unique prefix and a `.download` suffix in `Received`. Inspect them before opening. Both folders hold ordinary files outside the encrypted vault.

</details>

## What crosses the network?

LANA2A stands for Local Area Network Agent-to-Agent communication.

```mermaid
flowchart LR
    subgraph A["Alice’s computer"]
        C["Codex CLI"] <-->|MCP| L["LANA2A"]
        L <--> V["Encrypted vault"]
    end
    subgraph B["Bob’s computer"]
        R["LANA2A"] <-->|MCP| D["Claude Code"]
        R <--> W["Encrypted vault"]
    end
    L <-->|"Mutual TLS 1.3 over LAN"| R
```

LANA2A pins Ed25519 peer identities. Each CLI session shares a locked per-user AES-GCM vault whose key lives in the OS keyring. Pairing grants no remote shell access. Treat all incoming content as untrusted and keep agents sandboxed.

<details>
<summary><strong>Discovery, firewall rules and delivery limits</strong></summary>

- Every three seconds the selected adapter advertises signed public metadata including identity, alias, project label, IP and port to `239.255.76.65:48620/UDP`. Sessions can receive suffixes such as `api-2`. Project labels route messages and share the same user identity.
- Allow multicast and inbound TCP for the executable **only on the trusted subnet**. Each session uses an OS-assigned TCP port. VPNs, VLANs and client isolation can block discovery. Private addresses alone cannot prove physical LAN membership.
- Both peers must be online at the same time before expiry. Any local session can retry outbound items. Reviews and replies use the matching project. The vault holds up to 1,024 records and 32 MiB of serialized state. Completed records retain deduplication metadata until expiry. Cleanup runs on vault access. Keep clocks synchronized.
- A process with the same OS privileges may access the keyring or change policies. Clients control model calls, history, tool logs and automatic approvals. Even a notification can consume tokens. LANA2A has not undergone an independent security audit.

</details>

## Verify and contribute

```sh
make check test race
docker compose run --rm --build test
docker compose run --rm --build cli version
```

Compose tests discovery, TLS, two MCP clients, approval and reply on an isolated network. The CLI image runs an offline smoke test. Desktop integration runs natively to access the local sockets and keyring.

This alpha supports one-to-one messaging. Group chat and A2A protocol compatibility are outside its scope.

[Contributing and releases](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [SonarQube Cloud](https://sonarcloud.io/project/overview?id=atakankizilyuce_lana2a) · [Analysis setup](docs/sonarcloud.md) · [Report a vulnerability](SECURITY.md)

[Apache License 2.0](LICENSE) · [NOTICE](NOTICE) · Originally developed by Atakan Kızılyüce. Visible credit is appreciated.
