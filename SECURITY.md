# Security Policy

## Supported Versions

| Version | Supported |
| --- | --- |
| `0.1.x` | Yes |

## Reporting a Vulnerability

If you discover a security vulnerability in Menvia — especially in privileged cleanup (`--privileged-clean`), filesystem deletion safety, IPC handling, or Crash Recovery — please **do not** open a public issue.

Instead, report it privately via **GitHub Security Advisories**:

- https://github.com/markho930903/Menvia/security/advisories/new

Please include:

- A clear description of the vulnerability and its potential impact.
- Steps to reproduce (and a minimal proof of concept if applicable).
- Your macOS version, architecture, and Menvia version/build.

We will acknowledge receipt and aim to coordinate a fix and disclosure responsibly.

## Security & Privacy Model

- **Local-first**: Menvia requires no account, performs no analytics or telemetry, and makes no outbound network requests during normal operation. The Network monitor sends a single ICMP ping to your local IPv4 default gateway only when you explicitly request a latency test.
- **No persistent root daemon**: System-level cleanup, local snapshots, and maintenance tasks execute only after explicit confirmation via an on-demand system administrator prompt (`--privileged-clean`). Menvia does not install persistent root daemons or LaunchDaemons.
- **Hashed cleanup exclusions**: Path-based exclusions in `clean.json` are stored as SHA-256 digests rather than plaintext paths.
- **Clipboard safeguards**: Manual clipboard snippets are cleared on exit by default and skip common secret/temporary pasteboard types.
- **Privacy-safe diagnostics**: The "Copy environment diagnostics" action exports only status enums, app version, and boolean flags — never personal paths, app lists, or filenames.
- **Non-public macOS APIs**: Menu bar control and certain temperature sensors rely on runtime-probed private macOS APIs. See [README](README.md) for compatibility and recovery details.
