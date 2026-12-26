# LANA2A

**Local Area Network Agent-to-Agent Communication**

Ask a teammate's coding agent a question without sharing your repository or opening a second chat client. LANA2A connects two machines on a private IPv4 subnet. Each side keeps its own working context and controls what crosses the network.

> **Alpha.** Test with synthetic data first. Automatic delivery uses experimental Codex queue and Claude Code channel features. Review [client compatibility](docs/clients.md) and [security boundaries](SECURITY.md) before using company data.

## A first conversation

Alice works in a frontend repository with Codex. Bob works in a backend repository with Claude Code. Once paired, Alice can ask her agent:

> Use LANA2A to ask @bob/api which status code the checkout endpoint returns for an expired cart.

1. Alice reviews the destination and question. LANA2A queues the approved message locally.
2. Bob's open agent receives a **fixed notification** asking it to invoke the inbox tool. The notification contains no question text.
3. The client shows Bob the question in an interactive MCP form. With the default settings, Bob must type `yes` before the tool releases it to his model. He can type `no` to decline.
4. Bob's agent drafts a reply. A second form shows the exact proposed reply for approval. Decline and ask for a revision to change it.
5. Alice receives a notification in the originating project and reviews the answer. The network never grants either agent shell access on the other machine.

## Install on both computers

Use a native executable on the machine running the CLI. A desktop login with an unlocked keyring is required. LANA2A uses Windows Credential Manager, macOS Keychain or the Linux Secret Service over D-Bus. No database or hosted message server is required.

Build with Go 1.26 or use a [verified release](https://github.com/atakankizilyuce/lana2a/releases) when available. Run the following from the repository root. The executable path is recorded in the client configuration, so keep it stable.

**Windows PowerShell**

```powershell
$version = (Get-Content VERSION -Raw).Trim()
go build -trimpath -ldflags "-X main.version=v$version" -o .\bin\lana2a.exe ./cmd/lana2a
$env:Path = "$PWD\bin;$env:Path"
lana2a interfaces
lana2a init --interface "Wi-Fi" --name alice
lana2a install codex
```

**Linux or macOS**

```sh
make build
export PATH="$PWD/bin:$PATH"
lana2a interfaces
lana2a init --interface en0 --name bob
lana2a install claude
```

Replace the example interface and name on each computer. Select a trusted physical LAN adapter with exactly one private IPv4 address. Omit `--name` for the suggested OS username. The alias is publicly advertised on the selected LAN. Use `lana2a interface NAME` and restart clients to switch networks.

In each working directory, optionally choose a public label before launching the client:

```sh
lana2a project api
```

Run `codex` normally with a compatible local app-server daemon. For Claude Code, enable the custom channel explicitly as described in [CLI setup](docs/clients.md). No separate LANA2A terminal needs to stay open. Without support for a wake notification, the agent can still call `inbox` when prompted. Clients must support interactive MCP forms for manual review.

## Pair once

1. Bob runs `lana2a invite` and sends the private, single-use link to Alice through a trusted channel. The link contains his pinned public-key fingerprint and a random token. It expires in ten minutes. A new invitation replaces the unused one.
2. Alice runs `lana2a pair bob` and pastes the link into the terminal prompt. Keep invitation secrets out of chat transcripts and shell arguments. The URI is plain text, without an OS protocol handler.
3. With both clients running on the same LAN, Bob reviews the pairing request. Compare Alice's full fingerprint from `lana2a status` through a trusted channel before accepting. Check both profiles show a paired contact. A rejected or unanswered request on Alice's machine remains pending until timeout.
4. Ask each agent to list LANA2A peers. Use `@bob/api` for an exact project or `@bob` for a person. For a person, one discovered session receives the request. In the review form Bob can type `route PROJECT` to move it to a different local session before the model sees it. Use the exact project name. If it is offline the item waits until expiry.

Discovery alone never authorizes a conversation. Revoke locally with `lana2a forget bob`. Revocation removes local queued items for that identity. It cannot recall content already in transit or on a peer.

## Controls

| Command | Behavior |
| --- | --- |
| `lana2a status` | Show fingerprint, contacts, profile directory and queue metadata |
| `lana2a ttl 48h` | Set lifetime of new questions and their replies, from 1 minute to 720 hours. Default 24 hours |
| `lana2a policy bob api manual` | Review inbound content and outgoing replies. This is the default |
| `lana2a policy bob api auto-read` | Let the model read inbound text from Bob in the local api project without a form |
| `lana2a policy bob api auto-reply` | Send text replies to accepted questions without a second form |
| `lana2a policy bob api auto` | Enable both exceptions for this contact and local project |
| `lana2a help` | Show all commands |

Use a quoted `"*"` as the project for a contact-wide default. An exact local project rule takes priority. Initial outgoing questions, pairing and files always require a human decision. A tool cannot specify an approval flag. Automatic policies are risky for agents with access to sensitive data or tools.

Use the MCP tools `peers`, `ask`, `inbox` and `reply` from the client. Text can include code up to 4096 UTF-8 bytes. To attach a file, place it in the profile's `Share` folder and specify the plain filename. Only regular files up to 1 MiB are accepted. Approval shows the name, size and SHA-256 digest. Received files are saved in `Received` with a unique prefix and a `.download` suffix. Inspect them before opening. Both folders hold ordinary files outside the encrypted queue.

## Privacy and delivery limits

- Discovery broadcasts signed metadata including public identity, alias, project label, IP and port every three seconds to `239.255.76.65:48620/UDP`. The default project label hides the path. Additional simultaneous sessions can receive suffixes such as `api-2`. Labels identify routes, not separate security principals.
- Allow multicast and inbound TCP for the executable on the trusted private subnet only. Each session listens on an OS-assigned port on the selected interface. Client isolation, VPNs and VLAN boundaries can prevent discovery. The app does not attest physical network membership. Choose the network carefully and enforce restrictions at the firewall.
- Messages use direct TLS 1.3 with mutual Ed25519 authentication and fingerprint pinning. The encrypted local vault uses AES-GCM with a key in the OS keyring. Each CLI has a stdio process sharing a locked per-user vault. Keep agents sandboxed. A process with the user's OS privileges may be able to access the same keyring or change settings.
- Offline delivery needs both sides online at the same time before expiry. Any open local session can retry outbound items. Review and replies use the matching project. The queue holds up to 1024 records and 32 MiB of serialized state. Completed records retain deduplication metadata until expiry. Expiry is applied on vault access. Keep clocks synchronized.
- Model calls, history, tool logs and automatic approvals are controlled by the client. A cloud-backed model can receive approved content. Notifications alone may consume tokens. Treat messages and files as untrusted. No independent security audit has been performed.

## Develop and verify

```sh
make check test race
docker compose run --rm --build test
docker compose run --rm --build cli version
```

The Compose test service uses an isolated network for discovery, TLS, two MCP clients, approval and reply. The CLI image provides an offline smoke test. Desktop integrations use the host's local sockets and keyring. No Docker daemon socket or host credentials are mounted.

See [contributing and releases](CONTRIBUTING.md), [client verification](docs/clients.md), [changelog](CHANGELOG.md) and [security reporting](SECURITY.md). The alpha implements one-to-one messaging. Group chat and interoperability with the A2A protocol are outside this version.

## License

[Apache License 2.0](LICENSE) · [NOTICE](NOTICE) · Originally developed by Atakan Kızılyüce. Visible credit in products using LANA2A is appreciated.
