# Security

## Reporting a vulnerability

[Report vulnerabilities privately on GitHub](https://github.com/arabcoders/dcompose/security/advisories/new). Include:

- What an attacker can do
- A working reproduction or proof of concept
- The server and node versions
- Relevant configuration with secrets removed

Report runtime and tool vulnerabilities upstream unless the DCompose integration causes the problem or bypasses access checks.

## Supported versions

Only the current version is supported.

## Administrator access

DCompose has one local administrator. Anyone with a login or the server API key controls every configured node.
A node API token controls every stack on that node. Share credentials only with trusted host administrators.

Every node receives all saved registry logins. Any node administrator can read them.

## Expected host access

DCompose does not sandbox Compose files or shell commands. Authorized users can:

- Deploy arbitrary images and run commands in containers.
- Use privileged containers, host mounts and host namespaces when the runtime permits them.
- Read or change host files through those mounts, including files outside the stacks directory.
- Read stack `.env` files and other secrets accessible through these operations.

Rootful Docker or Podman can grant full root access to the host through the runtime socket.
Running `dagent` in a container or as a separate Unix user does not limit that access.
Rootless Podman uses the permissions of the user running Podman.

`stacks_dir` sets the location of stack files. It does not restrict host mounts.

## SSO and sessions

Every accepted OIDC identity signs in as the same administrator, regardless of roles, groups or claims.
Restrict access to the client at your identity provider.

Disabling an identity or ending its provider session does not revoke the local DCompose session.
DCompose logout removes the browser cookie without signing out of the provider.
A copied cookie remains valid until the session expires or the account credentials or signing key change.

## Reports we close

We close reports that only show:

- Host access or arbitrary command execution through the authorized features listed above.
- First-account creation while no account is configured.
- Administrative operations using valid administrator credentials or an authorized node API token.
- The OIDC and session behavior described above.

Report authentication bypasses and credential leaks, including one node obtaining another node's credentials.
Show how someone gained access without the required permissions.

Verify scanner and AI findings yourself. We close unreviewed reports without a working reproduction and demonstrated impact.
