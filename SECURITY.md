# Reporting a security issue

Treat the current alpha as experimental. Use synthetic data on an isolated LAN until your team has reviewed the implementation and the permissions of both agent clients.

Report suspected vulnerabilities through [GitHub private vulnerability reporting](https://github.com/atakankizilyuce/lana2a/security/advisories/new). If reporting is unavailable, contact the [maintainer](https://github.com/atakankizilyuce) privately or open an issue asking for a secure contact method without disclosing the bug.

Include the commit or version, OS, CLI versions, approval settings and a minimal reproduction with fake data. Never send keys, invitation tokens, real conversations, internal IP addresses or copies of the profile vault. Please allow time for investigation before publishing technical details.

## Scope

The maintainer reviews reports against `main` and the latest published version. Prioritize reports involving an unexpected recipient, approval bypass, message replay, profile disclosure, access outside the configured LAN, or unexpected file access.

Treat any remote message or file as untrusted. Peers can send misleading content even when their identity has been verified. Keep agents sandboxed. Review outgoing data, including any content an agent may send to its model provider. LAN transport encryption ends at each peer.
