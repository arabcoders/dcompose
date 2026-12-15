# Installation

## Requirements

The installer requires Linux (amd64 or arm64), Bash, curl, coreutils and sudo. Install these additional dependencies first:

- **Compose deployments and all nodes:** Docker or Podman, the Docker CLI and Compose plugin 2.35+.
- **Native services:** systemd, unzip and sha256sum.
- **Podman:** systemd. Use `docker compose`, not `podman-compose` or the `podman-docker` wrapper. No Docker daemon is required.
- **Server + node:** OpenSSL.

Use an HTTPS reverse proxy for network access to the web interface. Allow only the server through the node's firewall.

## Run the installer

The installer only supports new installations. It does not overwrite existing configuration, services or binaries.
Run it as your normal user, not with `sudo`. For rootless Podman, use the account that owns the containers.

```sh
curl -fL https://raw.githubusercontent.com/arabcoders/dcompose/master/install.sh -o install.sh
bash install.sh
```

Review the proposed commands, then install:

```sh
bash install.sh --execute
```

## Choose the deployment

- **Server + node:** Run both on this host. The installer pairs them automatically.
- **Server only:** Run the web interface and add nodes later.
- **Node only:** Manage this host from an existing server.

Choose Compose or native systemd services, then the stack and installation directories.
If you install the server, create an account when prompted.

Compose defaults to `ghcr.io/arabcoders/dcompose:latest`. Native services use the latest
[GitHub release](https://github.com/arabcoders/dcompose/releases). To pin a release, run
`bash install.sh --execute --version TAG` with a published tag. For the Compose development image, use `--version dev`.
Run `bash install.sh --help` for all options.

## After installation

For a server, sign in at the URL the installer prints.

For **Node only**, open **Nodes > Add node** on your server. Enter the node's HTTPS address and single-use
pairing token from its logs. Keep the token private. Use the address and port the server can reach through any
proxy or NAT. The default port is `9077`.

To verify the node before sending the token, copy the optional **TLS fingerprint** from the agent console.
A mismatch stops pairing.

## Manual installation and reference

- [Docker Compose file](compose.yaml) and [manual Docker setup](README.md#docker-deployment)
- [Native services](packaging/README.md) and [manual Podman setup](packaging/README.md#podman-nodes)
- [Server configuration](dcompose.example.toml) and [node configuration](dagent.example.toml)
- [FAQ](FAQ.md) for pairing, permissions and reverse proxy troubleshooting

## Upgrading

Back up configuration, secrets and application data first.

In `compose.yaml`, use `latest` for releases, `dev` for development or a specific release tag.
Run these commands from the directory containing `compose.yaml`:

```sh
docker compose pull
docker compose up -d
```

For native services, keep the previous binary for rollback. Download the release archive for your architecture.
Run `sha256sum --check SHA256SUMS` from the extracted directory. For the server:

```sh
sudo systemctl stop dcompose
sudo install -o root -g root -m 0755 dcompose /usr/local/bin/dcompose
sudo systemctl start dcompose
```

For a node, use `dagent` as the service and binary name. Install it at `/opt/dagent/dagent`.
For rootless Podman, use `systemctl --user` without sudo. Keep configuration and credentials in place.
After restarting, check the service logs and node connection.
