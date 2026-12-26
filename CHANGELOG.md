# Changelog

Versions follow [Semantic Versioning](https://semver.org/). A version in the repository may still be in preparation. See [GitHub Releases](https://github.com/atakankizilyuce/lana2a/releases) for published artifacts.

## [Unreleased]

- Explicit stable release checks, verified updates and offline rollback for managed installations.
- Windows and macOS installation checks for native keyring access and Codex registration across reinstalls.
- Guided terminal installation and optional Codex CLI and Claude Code marketplace plugins.
- Setup recognizes equivalent Codex registrations after client rewrites and refuses conflicting settings.
- Temporary Go downloads honor HTTPS proxy settings on supported Node.js releases.
- The isolated two-peer lab now covers Claude Code and mixed Codex CLI sessions.

## [v0.1.0-alpha.1] - In development

- Initial LAN messaging and human approval workflow for coding agents.
- Signed discovery certificates, standard TLS server checks and pinned Ed25519 peer identities. Update both peers together when testing earlier development builds.
- English and Turkish guides with an animated example and a CLI screenshot.
- Native CLI builds for Linux, macOS and Windows.
- Isolated Compose tests and checksummed release archives with GitHub build provenance.
