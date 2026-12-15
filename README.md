# DCompose

![Build Status](https://github.com/arabcoders/dcompose/actions/workflows/main.yml/badge.svg)
![MIT License](https://img.shields.io/github/license/arabcoders/dcompose.svg)
![Docker Pulls](https://img.shields.io/docker/pulls/arabcoders/dcompose.svg)
![GHCR Pulls](https://ghcr-badge.elias.eu.org/shield/arabcoders/dcompose/dcompose)

Manage Compose stacks on local and remote Docker or Podman hosts from one web interface.
[Dockge](https://github.com/louislam/dockge) inspired DCompose.

> [!WARNING]
> Before the first release, expect bugs and configuration changes.

![DCompose dashboard](frontend/public/screenshots/dashboard.jpg)

Run one `dcompose` server and one `dagent` per managed host. Only `dagent` needs access to Docker or Podman.

![One DCompose server connects to a dagent on each host](docs/brand/architecture.png)

## Installation

On Linux, [install the prerequisites](installation.md#requirements), then choose server, node, or both:

```sh
curl -fL https://raw.githubusercontent.com/arabcoders/dcompose/HEAD/install.sh -o install.sh
bash install.sh
```

The installer prints the proposed commands. Review them, then run `bash install.sh --execute` to install.

For manual setup, see [Docker](#docker-deployment), [native services](packaging/README.md) or
[Podman](packaging/README.md#podman-nodes).

## Docker deployment

Install Docker with Compose 2.35 or later. Download [compose.yaml](compose.yaml), then run:

```sh
echo "DCOMPOSE_UID=$(id -u)" >> .env
echo "DCOMPOSE_GID=$(id -g)" >> .env
install -d -m 0750 config/dcompose config/dagent
sudo install -d -m 0750 /opt/stacks
docker compose up -d
docker compose logs dagent
```

Open `http://<server-ip>:8080` and create your account. Then open **Nodes > Add node** and enter `dagent:9077`
and the **Pairing token** from the logs.

To add a node on another host, see [connecting nodes](FAQ.md#why-cant-my-node-connect).

### Your first stack

Click **Create stack**, choose a connected node and name the stack. Enter the Compose file and any `.env` variables.
**Save** writes the files without changing containers. **Save and deploy** also starts the stack.
A saved stack with no containers appears as **Draft**.

For existing deployments, see [using existing stacks](FAQ.md#how-do-i-use-existing-stacks).

### Private registries

In **Settings > Registries**, add logins or import selected entries from Docker's `config.json`.
Enter credentials from helpers or keychains manually. Every node receives saved logins, including changes made while offline.
See [how automatic updates use registry logins](FAQ.md#how-do-i-enable-automatic-updates).

## Security

> [!IMPORTANT]
> Anyone who can sign in can edit stacks and open container shells. Treat access to DCompose like access to your hosts.

Create your account before making the site public. Use an HTTPS reverse proxy and allow only the server to reach your nodes.
For SSO, restrict access at your identity provider. Everyone it accepts signs in as the same administrator.

## Documentation

- [Installation](installation.md) and [upgrades](installation.md#upgrading)
- [Server configuration](dcompose.example.toml)
- [Node configuration](dagent.example.toml)
- [FAQ](FAQ.md)
- [Security policy](SECURITY.md)

## Project policy

DCompose is built for my own needs and use cases. Discuss contributions with me and get approval before starting work. 
Unsolicited pull requests will be declined. Read [CONTRIBUTING.md](CONTRIBUTING.md). I use AI tools in this project. 
You're welcome to use DCompose if it works for you. However, if you object to AI tools, then simply put, this project 
is not good fit for you. Build your own using technologies you approve of.

## Other projects

* [WatchState](https://github.com/arabcoders/watchstate): Sync your media servers without relying on 3rd parties.
* [YTPTube](https://github.com/arabcoders/ytptube): Download manager and automation interface for yt-dlp.
* [Millwright](https://github.com/arabcoders/millwright): Automation interface for FFmpeg.
