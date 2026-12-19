# FAQ

## How do I install the native services?

See the [native service setup and systemd units](packaging/README.md).

## How do I use existing stacks?

Set `global.stacks_dir` to the parent of your stack directories. Each stack must be a real directory directly under it.
Use 1-128 lowercase letters, digits, underscores or hyphens. Start with a letter or digit.

Match the directory name to the existing Compose project name to avoid creating a second deployment.
DCompose uses the first file it finds in this order: `compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml`.
It does not merge overrides. Keep relative bind paths valid and give the node access to supporting files.

## How do I change the theme?

Open Appearance from the account menu and choose a theme. DCompose saves your choice in this browser.

## How do I reset my password?

Replace `admin` with your username. For a native install, use your service account and configuration path.

### Native service

```sh
sudo systemctl stop dcompose
sudo -u dcompose /usr/local/bin/dcompose --config /etc/dcompose/dcompose.toml --set-password --username admin
sudo systemctl start dcompose
```

### Docker Compose

Run from the directory containing `compose.yaml`, keeping your existing `DCOMPOSE_UID` and `DCOMPOSE_GID` values.

```sh
docker compose stop dcompose
docker compose run --rm --no-deps dcompose dcompose --set-password --username admin
docker compose start dcompose
```

## Where can I read logs?

Open **Logs** for application logs and failed command summaries. DCompose keeps one 10 MB file and three
rotated backups in `logs/` beside `dcompose.toml`.

The stack terminal shows container logs and live command output. Leaving the page clears the command output.

## Why can't my node connect?

- **Address:** Use the HTTPS address and port the server can reach. Publish the port (default `9077`) and allow the
  server through the firewall. Behind NAT or a proxy, use the external address. In a container, `localhost` points
  to that container. Use `dagent:9077` on the supplied Compose network.
- **Pairing:** In **Nodes > Add node**, enter the pairing token from the startup logs, not the API key.
- **After pairing:** Check the saved TLS fingerprint and API versions. In [agent.toml](dagent.example.toml),
  `auth.allowed_ips` can block requests even after pairing succeeds.

Read both logs for the rejection:

```sh
docker compose logs -f dcompose dagent
```

```sh
sudo journalctl -u dcompose -u dagent -f
```

## How do I pair a node again?

Choose **Nodes > Disconnect** to reset pairing.

If that fails or you lost the server configuration, stop the agent and edit `agent.toml`.
Set `paired = false` under `[global]`. Leave `node_id`, the API key and TLS credentials unchanged.
Restart the agent.

Copy the new pairing token from the agent logs into **Nodes > Add node**.

## Can I pause a node?

**Nodes > Pause** disconnects DCompose from the node until you select **Resume**. Containers keep running.

## Why is my stack's bind mount empty?

Compose resolves relative bind mounts from the stack directory. If the host and node paths differ, the mount can point
to an empty directory. Use the same absolute path for `global.stacks_dir` and both sides of the mount, such as
`/opt/stacks:/opt/stacks`.

## Can a node update its own stack?

Yes. Put the [supplied Compose file](compose.yaml) in a `dcompose` folder under your stacks directory.
Keep `DCOMPOSE_AGENT=true` on `dagent` only. Mount `/cache` as a volume and
[match the host and container stack paths](#why-is-my-stacks-bind-mount-empty).

During a self-update, a helper container saves command output until the node reconnects.
A failed update can leave the node offline. There is no automatic rollback.

For native nodes, [update binaries on the host](installation.md#upgrading). No label is needed.

## How do I enable automatic updates?

```yaml
x-dcompose-check-interval: 1w
x-dcompose-auto-update: true

services:
  database:
    image: postgres:17
    labels:
      io.dcompose.check-interval: 3d
      io.dcompose.auto-update: 'false'
```

Service labels override stack defaults independently. Checks default to the node's `image_check_interval`.
Automatic updates default to off.

- Intervals: `30m`, `12h`, `3d`, `1w`. Minimum `1m`. Use whole days or weeks.
- Set either `check-interval` above to `'off'` for manual checks only.

The server schedules checks. Nodes need registry access and resume checks after reconnecting.
Automatic updates pull and recreate only the selected running service. They leave dependencies and stopped services alone.

The global checker only uses logins with background checks enabled in **Settings > Registries**.
Manual checks, custom timers, pulls and deployments can use any matching login. They prefer logins with background checks off.
Registry rate limits pause checks for the affected registry or login.

## Where can I see what changed after an update?

The overview lists manual and automatic updates, including failed attempts.
After a successful stack update, each service whose image changed gets its own entry.
Open a stack to see the last successful update for each service.

Each node keeps the latest 500 results in `state/updates.json` under its configuration directory.
Clearing the logs preserves this history.

## Why does my stack show Partly running after a job succeeds?

By default, DCompose expects every service to keep running. For a job that runs once, add this label to the service:

```yaml
services:
  migrate:
    image: example/migrate:latest
    labels:
      io.dcompose.oneshot: 'true'
```

Deploy the stack to apply the label. If the job exits with code 0 and the other services keep running,
DCompose shows the stack as Running. The container still shows its exit code.

To apply this rule to every service on the node, set `ignore_successful_exits = true` under `[global]`
in [agent.toml](dagent.example.toml) and restart `dagent`. The default is `false`.
This option also covers manually stopped services that exit with code 0.

A nonzero or missing exit code does not count as success. A fully stopped stack still shows Stopped.

## How do I hide a stack from DCompose?

Add this at the top level of `compose.yaml`:

```yaml
x-dcompose-managed: false
```

DCompose hides the stack and excludes it from backups. Its name stays reserved.
Remove the line to manage the stack again.

## What do stack actions do?

- **Start / Deploy** runs `compose up -d`, applying saved configuration and creating or starting containers.
- **Restart** restarts containers without applying configuration changes.
- **Pull** downloads images without recreating containers.
- **Update** pulls images and recreates containers if a running image changed. A fully stopped stack stays stopped;
  a stack-wide update can bring up stopped services too. A service-only update leaves other services alone.

## What does deleting a stack remove?

- **Stop** stops containers without removing them.
- **Bring down** removes containers and Compose-managed networks. It keeps configuration files and volumes.
- **Delete stack** also removes its managed Compose file and `.env`, then the directory if empty. Volumes, bind-mounted 
  data and unrelated files stay.

Removing a container loses data stored only in its writable layer. If the directory has multiple recognized Compose
files, DCompose refuses deletion without stopping anything. Resolve the extra files on the host first.

## What if a container has no shell?

For a writable root filesystem, select **Shell > Open temporary shell**. The agent removes BusyBox on exit.
A crash or container stop can leave `/.dcompose-shell-<session-id>/` behind.
Native agents need `busybox-static` at `global.busybox_path` (default `/bin/busybox.static`).

For read-only containers, mount a directory with static BusyBox and its `sh` and `tr` links on `PATH`.
Recreate the container, then use **Shell**.

## How do I copy a stack to another node?

**Create copy** copies only the saved Compose and `.env` files. Before starting the copy, prepare the destination
paths, volumes, networks and supporting files.

Compose uses `.env` for interpolation. To pass variables into containers, use `environment` or `env_file`.

## How do I back up and restore DCompose?

Open **Backup** in the account menu. Select nodes and set a password for the encrypted ZIP.
The archive contains the selected nodes' Compose and `.env` files under `nodes/<node-id>/`.
It always includes `dcompose.toml` with credentials for all nodes and registries.

Back up volumes, bind-mounted data, supporting files, agent configurations and TLS credentials separately.

Restore the files manually:

1. Extract the archive with an AES-compatible ZIP tool and stop the affected services.
2. Restore `dcompose.toml` to the server's configuration directory.
3. Copy the contents of each `nodes/<node-id>/` to that node's `stacks_dir`.
4. Restore service account ownership and restrict access to configuration files and secrets.
5. Restart the services. This does not deploy stacks or restore application data.

## Why do live updates fail behind my reverse proxy?

Enable WebSocket upgrades and long-lived connections at `/api/events` for status, logs, operation output and shells.
In `dcompose.toml`, set `[global] origin` to your browser-facing HTTPS origin without a path and `secure_cookie = true`.
Restart the server.

Only if you also proxy a node:

- Enable upgrades at `/channel`, preserve bearer authentication and use the TLS public key pinned for that node.
- In `agent.toml`, set `auth.trusted_proxies` to the proxy's address and `auth.allowed_ips` to the DCompose server's address.
- Forward the server's address in `X-Forwarded-For`. For Nginx:

```nginx
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
```
