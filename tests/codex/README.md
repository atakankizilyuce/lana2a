# Two-peer Codex integration test

Run this optional Linux test from the repository root with Docker Engine, Python 3, Go and a native Linux Codex CLI binary. The lab uses two separate containers, network addresses, D-Bus sessions, GNOME keyrings, home directories and Codex app servers. It uses the production LANA2A binary, the actual MCP registration and the experimental Codex thread and tool APIs. Tested with Codex CLI 0.172.0-alpha.2.

```sh
CGO_ENABLED=0 make build
docker build -t lana-codex-lab tests/codex
python3 tests/codex/run.py
```

If `codex` is a launcher script, set `CODEX_BIN` to the absolute path of its native executable. For build networks requiring a trusted CA bundle, pass `--secret id=lab_ca,src=/path/to/bundle.pem` to Docker build. The Debian packages are installed only in the lab image.

The test driver creates a temporary bridge with IPv4 gateway assignment and IP masquerading disabled. The standard `--internal` bridge can filter multicast between different containers. No ports are published. Only the two executables and the peer script are mounted, read-only. Use a local Docker host and synthetic data. The lab does not mount a live profile, user credentials or a container engine socket. Each peer uses a local HTTP fixture on loopback to complete notification turns without a paid provider. The client may warn about unavailable nested user namespaces. The test never requests shell execution and does not require privileged containers.

## What passes

- Two separate client installations register the four tools. Repeating registration is safe.
- Alice discovers Bob. Bob receives a fixed notice before making any tool call. Pairing requires a matching fingerprint in the review form.
- A denied send stays local. A question, a rejected draft and a corrected reply exercise actual MCP forms. The reply references the original question.
- A declined read returns no question text. Alice receives a decline and a subsequent inbox check is empty.
- A file still requires consent under automatic policy. The recipient verifies the exact synthetic bytes and the download suffix.
- A queued question survives both app-server restarts. The test checks file permissions and absence of the plaintext in the vault, then verifies a single delivery.
- A project-specific message waits for the correct project and expires after one minute. Removing trust clears the next pending item and prevents a new send.

The driver answers forms and issues tool calls deterministically. It checks the exact notification consumed by Codex. It does not assess model behavior, terminal rendering, cloud retention or two physical hosts. Keep the manual release checks in [CONTRIBUTING.md](../../CONTRIBUTING.md).

For lower-level tests, run `make check test race` and `docker compose run --rm --build test`. Those tests include wrong identity and project, attachment snapshots and refusal, offline key recovery, failed writes, policy changes, tamper detection and expiry during review.
