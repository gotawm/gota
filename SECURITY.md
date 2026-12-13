# Security Policy

Gota is an experimental, native Wayland compositor for Linux. A compositor processes untrusted client requests and manages sensitive desktop resources, so security and correct native resource ownership are central to the project's design.

## Supported versions

Gota is currently in early development. There is no established stable release or long-term support branch. Until a stable support policy is announced, security fixes are handled on a best-effort basis, primarily on `main` and, where practical, the latest published pre-1.0 release if one exists.

| Version or branch | Security maintenance |
| --- | --- |
| `main` | Best-effort security fixes during development |
| Latest published pre-1.0 release, if available | Best effort; fixes may require upgrading |
| Older experimental releases or unsupported forks | No guaranteed backports |

Experimental builds are not recommended for security-sensitive or production environments. No fixed security response time, patch deadline or support period is guaranteed. This policy will be reviewed before the first stable release.

## Reporting a vulnerability

**Do not open a public issue, pull request or discussion containing an undisclosed vulnerability or exploit details.**

Use GitHub's [private vulnerability reporting](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/report-privately) for the [Gota repository](https://github.com/gotawm/gota):

1. Open the repository's [Security advisories](https://github.com/gotawm/gota/security/advisories) page.
2. Select **Report a vulnerability**.
3. Provide the relevant details through the private form.

This channel requires private vulnerability reporting to be enabled by the repository administrators. If the button is unavailable, contact a maintainer privately through an official contact method if one is published, or request that the repository enable private reporting without disclosing the vulnerability publicly. Do not include sensitive details in that request.

If the issue is clearly in an upstream dependency, use that project's security reporting process as well, and tell Gota's maintainers privately if Gota is affected. Avoid sending undisclosed vulnerability details to unrelated projects.

## What to include

A useful report contains, where available:

- Affected Gota version, commit hash and relevant native dependency versions.
- Affected component, operating system, host compositor, GPU/driver and session mode if relevant.
- A description of the issue, its security impact, and the conditions required to trigger it.
- Minimal, safe reproduction steps or a proof of concept demonstrating the issue in a controlled test environment.
- Expected and observed behavior, sanitized logs, and relevant source locations.
- Suggested mitigations or fixes, if known, and any existing advisory identifier.

Do not include real credentials, private keys, personal data or unrelated client contents. Avoid uploading malicious payloads or sensitive information to public services.

## Scope

Security reports may concern implemented functionality in Gota and its official components. Relevant classes include:

- Unauthorized access to input events, client surfaces, screen capture or clipboard data.
- Session isolation failures, privilege escalation or permission bypasses.
- Memory corruption, use-after-free, double destruction or unsafe CGO pointer/callback handling.
- Malformed Wayland protocol messages that cause security-relevant failures.
- Unauthorized IPC access, unsafe command handling or resource exhaustion, once IPC exists.
- Configuration, packaging, dependency or build-chain vulnerabilities.
- Lock-screen or portal security failures, once those components exist.

Planned features are not evidence that those components have been implemented. Ordinary crashes, layout bugs, unsupported hardware and usability problems without a security impact generally belong in the public issue tracker. A crash triggered by an untrusted client may nevertheless be security-relevant; report privately when unsure.

## Responsible research

Test on systems and data you own or are explicitly authorized to use, preferably in a nested or isolated environment. Minimize impact, avoid accessing other users' information, and stop testing if it affects systems outside your authorization. Do not intentionally disrupt project services, other users' sessions or infrastructure.

## Coordinated disclosure

Maintainers will aim to acknowledge reports, assess impact, reproduce the issue and coordinate an appropriate fix or mitigation as volunteer availability permits. Additional information may be requested through the private channel.

Please coordinate public disclosure with the maintainers to allow a reasonable opportunity for investigation and remediation. When appropriate, the project may publish a GitHub Security Advisory with affected versions, mitigations, fixes and reporter credit (subject to the reporter's preferences). A CVE may be requested where warranted; not every report requires one.

There is currently no bug bounty program or guaranteed financial reward. Good-faith vulnerability reports are appreciated.

## Security engineering principles

Gota's development follows least privilege, explicit resource ownership, safe shutdown, dependency review and honest verification. Native operations and callbacks must respect the selected backend's lifetime and threading rules. Future IPC should use a user-private socket, validate inputs and bound resource use. Screen sharing and session locking must meet their security requirements before being advertised as supported.

For further technical guidance, see [AGENTS.md](AGENTS.md) and [the architecture document](docs/architecture.md).
