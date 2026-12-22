# Security Policy

Data safety and user privacy are the top priorities of **MacSpace**.

## Supported Versions

| Version | Supported |
|---|---|
| `1.0.x` (latest release) | Yes |
| `< 1.0.0` | No |

## Reporting a Vulnerability

Please **do not** disclose security vulnerabilities (such as path traversal, symlink escapes, TOCTOU races, cleanup-plan bypasses, or XSS) in public GitHub issues.

Instead, please report them privately using one of these methods:

1. **Preferred:** Open a private report via **GitHub → Security → Advisories → Report a vulnerability** on [vishalHasGithub/MacSpace](https://github.com/vishalHasGithub/MacSpace/security/advisories).
2. If private advisories are unavailable, open a minimal public issue asking for a private contact method without including exploit details or personal paths.

Please include:
- A clear description of the issue and potential impact
- MacSpace version, macOS version, and CPU architecture (`arm64` / `amd64`)
- Safe reproduction steps using temporary directories (never real user data)

## Security Architecture & Policy

For the full list of protected locations, fail-closed validation gates, and threat mitigations, see:
- [docs/SECURITY_POLICY.md](docs/SECURITY_POLICY.md)
- [docs/THREAT_MODEL.md](docs/THREAT_MODEL.md)
