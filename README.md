<p align="right"><strong>English</strong> · <a href="README.tr.md" lang="tr">Türkçe</a></p>

# LANA2A

**Ask a teammate’s coding agent a question without leaving your terminal.** Codex CLI and Claude Code can exchange questions, code snippets and files directly over a private LAN. By default, each person approves what their model reads and sends.

[![Visit the LANA2A website in English](https://img.shields.io/badge/Website-English-166B57)](https://atakankizilyuce.github.io/lana2a/)
[![CI on main](https://github.com/atakankizilyuce/lana2a/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/atakankizilyuce/lana2a/actions/workflows/ci.yml?query=branch%3Amain)
[![SonarQube Cloud on main](https://github.com/atakankizilyuce/lana2a/actions/workflows/sonarcloud.yml/badge.svg?branch=main)](https://github.com/atakankizilyuce/lana2a/actions/workflows/sonarcloud.yml)
[![CodeQL on main](https://github.com/atakankizilyuce/lana2a/actions/workflows/codeql.yml/badge.svg?branch=main)](https://github.com/atakankizilyuce/lana2a/actions/workflows/codeql.yml)
[![Latest stable release][stable-badge]](https://github.com/atakankizilyuce/lana2a/releases)
[![Go version](https://img.shields.io/github/go-mod/go-version/atakankizilyuce/lana2a/main?label=Go)](go.mod)
[![License](https://img.shields.io/github/license/atakankizilyuce/lana2a)](LICENSE)

![Alice asks Bob’s API agent about an expired cart. Bob approves reading the question and sending the answer. Alice receives HTTP 410 Gone in her web project.](docs/readme/exchange.svg)

[Install](#install) · [Pair two computers](#pair-two-computers) · [Try a question](#try-a-question) · [Troubleshooting](#troubleshooting) · [CLI reference](#cli-reference)

> **[v0.1.0-alpha.1](VERSION) · Experimental.** Try the walkthrough with sample data. Messages are encrypted between peers. Your client may send approved content to a cloud model or keep it in logs. Read the [security guidance](SECURITY.md) before sharing company data.

## What can I do with LANA2A?

| Goal | Example prompt for your agent |
| --- | --- |
| Find a teammate | “Use LANA2A to list online contacts and their active projects.” |
| Ask about a specific project | “Ask `@bob/api` which fields are required in a checkout request.” |
| Share a sample file | “Attach `example.json` from my `Share` folder to the question.” |
| Check for replies | “Check my LANA2A inbox.” |

If the recipient is offline, the question waits in your encrypted local queue for 24 hours by default. Delivery retries while both sessions are online before the deadline.

## Before you start

Alice uses Codex CLI for a checkout page. Bob uses Claude Code for the API. They can also use the same client. On each computer, check the following before setup.

- Connect to the **same trusted private IPv4 subnet**. Unlock Windows Credential Manager, macOS Keychain or Linux Secret Service.
- Use a client that supports interactive MCP approval forms.
- Install Node.js 22+ with npm. Setup needs internet access. Your client starts LANA2A automatically, with no separate chat app, database or relay.

## Install

### 1. Choose a name and register the client

For direct registration, run **only your client’s command** in a trusted terminal directory. The value after `--name` is your public LAN alias. If you prefer a marketplace plugin or a manual build, skip to the alternatives below.

**Alice · Codex CLI**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main codex --name alice
```

**Bob · Claude Code**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main claude --name bob
```

Review the GitHub `main` source before running it. Setup builds locally with Go 1.26+ and asks before downloading a temporary, checksum-verified toolchain if needed.

**Enter the number of your trusted physical adapter** with one private IPv4 address. Setup creates your identity and registers LANA2A for your OS account. Omit `--name` to reuse an existing profile.

<details>
<summary>Alternative installation via a client marketplace</summary>

Use this route instead of direct registration for that client. You need Git and a client supporting third-party plugins. On each machine, set up the profile once. Replace `alice` with `bob` on Bob’s computer.

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main profile --name alice
```

For Codex CLI, run both commands.

```sh
codex plugin marketplace add atakankizilyuce/lana2a
codex plugin add lana2a@lana2a-local
```

For Claude Code, run the following command.

```sh
claude plugin install lana2a --marketplace atakankizilyuce/lana2a
```

The plugin uses Node on PATH to start the installed executable. See the [installation guide](docs/install.md) for reviewed checkouts, verification and removal.

</details>

<details>
<summary>Alternative installation from a reviewed checkout with Go 1.26+</summary>

Build from the repository root. Keep the executable in that location after registration. These examples set up Alice’s client. Bob uses `lana2a setup claude --name bob` for the last command.

**Windows · PowerShell**

```powershell
$version = (Get-Content VERSION -Raw).Trim()
go build -trimpath -ldflags "-X main.version=v$version" -o .\bin\lana2a.exe ./cmd/lana2a
$env:Path = "$PWD\bin;$env:Path"
lana2a setup codex --name alice
```

**macOS and Linux · Bash or Zsh**

```sh
make build
export PATH="$PWD/bin:$PATH"
lana2a setup codex --name alice
```

Continue with `lana2a status` below. You already set PATH for this shell.

</details>

### 2. Check the installation

After `npx` setup, add `lana2a` to PATH in each terminal where you need the command. These changes last for the current shell.

**Windows · PowerShell**

```powershell
$env:Path = "$HOME\.lana2a\bin;$env:Path"
lana2a status
```

**macOS and Linux · Bash or Zsh**

```sh
export PATH="$HOME/.lana2a/bin:$PATH"
lana2a status
```

Check the alias and adapter. Keep the `Fingerprint` line handy for pairing. The `Profile` path shows where LANA2A stores your local data.

### 3. Give each project an address

Run `lana2a project` with a label in your project folder, then start the client there.

| Person | From this folder | Run | Then start | Address |
| --- | --- | --- | --- | --- |
| Alice | Checkout frontend | `lana2a project web` | `codex` | `@alice/web` |
| Bob | API repository | `lana2a project api` | `claude` | `@bob/api` |

The label hides your folder path. Without one, LANA2A generates an opaque identifier. Check `/mcp` for LANA2A in each client. Leave both sessions open and use a second terminal for pairing.

### Update the installed executable

The terminal installer above builds from `main`. It does not track stable releases automatically. Run `lana2a update --check` to look for a newer stable GitHub release. Close your clients, run `lana2a update` and confirm to install it. Use `lana2a rollback` to restore the previous executable offline. See [verification requirements and recovery](docs/install.md#update-and-rollback).

## Pair two computers

1. **Bob** runs `lana2a invite` and sends the single-use link to Alice over a trusted private channel. It contains a secret, expires in ten minutes and replaces any unused link.
2. **Alice** runs `lana2a pair bob`. Paste the link only at the terminal prompt. Keep it out of agent chat and command arguments. The name `bob` is Alice’s local name for this contact.
3. **Bob** asks his agent to call the LANA2A `inbox` tool. The pairing form shows Alice’s fingerprint. Compare the **entire fingerprint** with Alice’s `lana2a status` using a trusted channel. Enter `yes` only if it matches.
4. **Both** run `lana2a status`. Wait for `paired` on both computers. Then ask each agent to list LANA2A `peers`. Alice should see `@bob/api` under `Online` and Bob should see `@alice/web`.

A nearby device listed under `NearbyUnverified` has no messaging permission. A rejected or unanswered pairing stays `pending` on Alice’s side until it expires.

## Try a question

For this example, assume Bob’s test API returns `410 Gone` for expired carts. If you are using empty folders, give Bob’s agent that fact as sample context first.

**Alice pastes this into Codex CLI**

> Use LANA2A to ask `@bob/api` which HTTP status checkout returns for an expired cart.

1. **Alice reviews the outgoing question.** Check the destination and exact text in the `ask` form. Enter `yes` to queue it. A queue ID confirms local storage.
2. **Bob reviews the incoming question.** Ask Claude Code to call LANA2A `inbox` if no notice appears. Enter `yes` to let the model read the question, or `no` to send a decline without sharing the text with the model.
3. **Bob reviews the draft.** If needed, ask the agent to use `reply` with the original question ID. Enter `yes` to send the answer. Choosing `no` here cancels the draft so Bob can request a revision.
4. **Alice opens the reply** in the original `web` session using `inbox`. Enter `yes` to share it with Codex. The expected answer in this example is **HTTP 410 Gone**.

To reach any one of Bob’s sessions, address `@bob`. During review Bob can enter `route api` to move that question to his local `api` session. A question addressed directly to `@bob/api` stays with that project.

## Troubleshooting

| Symptom | What to try |
| --- | --- |
| No notification | Try “Check my LANA2A inbox.” Each call handles one item. Notices contain no peer text. Codex needs a [local daemon and queue support](docs/clients.md#codex-cli). Claude requires a separate channel opt-in for [direct registration](docs/clients.md#claude-code) or the [plugin](docs/install.md#marketplace-plugin). |
| No approval form | Check `/mcp` and restart the client in a trusted project. A missing or cancelled form grants no permission. |
| Missing peer or wrong project | Check `lana2a status` and `peers` on both sides. Restart in the labeled directory. Concurrent sessions can have suffixes such as `api-2`. Check the subnet and firewall rules below. |
| The recipient is offline | Messages wait in the encrypted local queue. Reopen the target project while both devices are online. Delivery retries automatically. The reply shares the question’s original deadline, 24 hours by default. |

## CLI reference

![Terminal showing the LANA2A version, the api project label and the 24-hour message lifetime.](docs/readme/cli.png)

| Command | What it does |
| --- | --- |
| `lana2a status` | Show identity, contacts and queue metadata. |
| `lana2a interface NAME` | Switch adapters. Restart the clients afterward. |
| `lana2a ttl 48h` | Give new questions 48 hours. The allowed range is 1 minute to 720 hours. |
| `lana2a policy bob web manual` | Restore manual review for Bob in Alice’s local `web` project. |
| `lana2a forget bob` | Revoke trust and remove Bob’s local queue entries. Data already in transit or delivered cannot be recalled. |

<details>
<summary>Send a file or code snippet</summary>

Each message can contain 4,096 UTF-8 bytes of text or code. Under the `Profile` path from `lana2a status`, place one regular file up to 1 MiB in `Share`. Ask the agent to attach it by name, such as `example.json`. Review the name, size and SHA-256 digest. Approved files appear in `Received` with a unique prefix and a `.download` suffix. Inspect them before opening. Both folders are outside the encrypted vault.

</details>

<details>
<summary>Change which actions need approval</summary>

Reading messages and sending replies require approval by default. In the `policy` command, `auto-read` lets the model read incoming text, `auto-reply` lets it send text replies to accepted questions, and `auto` enables both. Use `"*"` for all local projects with that contact. A project-specific rule takes priority.

Pairing, sending a new question and sharing files always require human approval. Consider the model’s access to tools and secrets before granting exceptions.

</details>

## What crosses the network?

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

LANA2A pins Ed25519 identities and encrypts messages end to end between paired computers. Sessions under one OS account share an AES-GCM vault whose key is in the OS keyring. Pairing grants no remote shell access. Keep agents sandboxed and treat incoming data as untrusted.

<details>
<summary>Discovery, firewalls and storage limits</summary>

- Every three seconds, the selected adapter advertises signed identity, alias, project label, IP and port information to `239.255.76.65:48620/UDP`. These details are visible to other devices on the network.
- Permit multicast and inbound TCP for LANA2A only on the trusted subnet. The OS assigns each session a TCP port. VPNs, VLANs and client isolation can block discovery. A private IP alone cannot prove physical proximity.
- The vault holds up to 1,024 records and 32 MiB of serialized state. Completed records retain deduplication metadata until expiry. Cleanup runs on vault access. Keep system clocks synchronized.
- Processes with the same OS privileges may access the keyring or change policies. Client notifications can trigger model usage and costs. LANA2A has not undergone an independent security audit.

</details>

## Verify and contribute

```sh
make check test race
docker compose run --rm --build test
docker compose run --rm --build cli version
```

Compose tests discovery, TLS, two MCP clients, approval and reply on an isolated network. The CLI image checks offline startup. Desktop integration runs natively for keyring and socket access. This alpha supports one-to-one messaging. Group chat and A2A protocol compatibility are outside its scope.

[Installation and removal](docs/install.md) · [Client compatibility](docs/clients.md) · [Contributing and releases](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [SonarQube Cloud](https://sonarcloud.io/project/overview?id=atakankizilyuce_lana2a) · [Analysis setup](docs/sonarcloud.md) · [Report a vulnerability](SECURITY.md)

[Apache License 2.0](LICENSE) · [NOTICE](NOTICE) · Originally developed by Atakan Kızılyüce. Visible credit is appreciated.

[stable-badge]: https://img.shields.io/badge/dynamic/xml?url=https%3A%2F%2Fimg.shields.io%2Fgithub%2Fv%2Frelease%2Fatakankizilyuce%2Flana2a%3Flabel%3Dstable%26sort%3Dsemver&query=concat%28substring%28%27none+yet%27%2C1%2C10%2Anot%28starts-with%28%2F%2A%2F%2A%5B1%5D%2C%27stable%3A+v%27%29%29%29%2Csubstring%28substring-after%28%2F%2A%2F%2A%5B1%5D%2C%27%3A+%27%29%2C1%2C60%2Astarts-with%28%2F%2A%2F%2A%5B1%5D%2C%27stable%3A+v%27%29%29%29&label=Stable+release&color=545b67
