# Contributing

DCompose is my own little pet project that was inspired by [Dockge](https://github.com/louislam/dockge). I have 
specific requirements and preferences for how this project is developed and maintained. Discuss your change and get 
explicit approval before starting work or opening a pull request. Unsolicited pull requests will be closed without 
review.

## Before you start

Report [security issues privately](SECURITY.md). For bugs, questions or proposals, open a GitHub issue.
Describe the problem, your proposed fix and who it affects.

I prioritize bug fixes, functional improvements and measurable performance gains.
For interface changes, explain what task the current design makes difficult.

## AI-assisted work

AI tools are allowed, you don't need to disclose their use. You're responsible for every change: understand it, review
it against the existing code, test it and be able to explain how it works and why. Unreviewed generated code, tests or
documentation will be rejected. Write tests that check behavior, not just increase coverage.

## Development setup

Branch from `dev`:

```sh
git switch dev
git pull origin dev
git switch -c feature/descriptive-name
```

Install [mise](https://mise.jdx.dev/getting-started.html). From the repository root, install the tools,
frontend dependencies and pre-commit hook:

```sh
mise install
bun --cwd=$PWD/frontend/ install --frozen-lockfile
.githooks/install
```

The installer keeps existing hooks unless you pass `--force`. Put executable checks in `.git/hooks/pre-commit.d/`.
Use its `backend/` or `frontend/` subdirectories to run checks only for those changes.

## Check changes

```sh
.githooks/pre-commit             # staged files
.githooks/pre-commit --unstaged  # unstaged and untracked files
.githooks/pre-commit --all       # all tracked files
```

Frontend:

```sh
bun --cwd=$PWD/frontend/ lint
bun --cwd=$PWD/frontend/ lint:tsc
bun --cwd=$PWD/frontend/ test
bun --cwd=$PWD/frontend/ format:check
```

Go:

```sh
mise exec -- golangci-lint fmt ./cmd/... ./internal/...
mise exec -- golangci-lint run ./cmd/... ./internal/...
mise exec -- go test -race ./cmd/... ./internal/...
```

Go formatting uses gofmt and golines with a 140-column target. Pre-commit and CI check formatting without rewriting files.

## Local hot reload

Start the server without the embedded frontend:

```sh
mise run dev:server
```

For a custom [configuration file](dcompose.example.toml), run:

```sh
mise run dev:server --config /path/to/dcompose.toml
```

The tasks inherit shell variables such as `DCOMPOSE_CONFIG_DIR`. They do not load `.env` or token files.
Run Nuxt in another terminal:

```sh
NUXT_API_URL=http://127.0.0.1:8080/api/ bun --cwd=$PWD/frontend/ dev
```

Open `http://localhost:8082` and leave secure cookies disabled for HTTP. For OIDC, register
`http://localhost:8082/api/auth/oidc/callback` and set `auth.oidc.redirect_uri` to that URL.

Restart the backend after editing runtime configuration. A failed Go build leaves it stopped until a build succeeds.

### Optional node

In another terminal, run:

```sh
mise run dev:agent --config /path/to/agent.toml
```

The node needs Docker or Podman, Docker Compose 2.35+ and a writable stack directory. See
[node setup](packaging/README.md#docker-node-setup) for runtime requirements and permissions. Node restarts interrupt
active operations, logs and shells.

## Build from source

Generate the frontend and embed it in the server binary:

```sh
bun --cwd=$PWD/frontend/ generate
go build -tags embed -o dist/dcompose ./cmd/dcompose
go build -o dist/dagent ./cmd/dagent
```

The deployed server includes the web interface and doesn't need Go or Bun.

## Pull requests

Target `dev`. I close pull requests to `master` without review.
Link the approved issue, explain the change and list any breaking changes or setup steps.
Run the relevant checks and update the documentation.

## API versions

`GET /api/version` returns the server's application version, API version and supported node API version. A node's
authenticated `/health` response returns its application version, API version and host details.

API versions live in `internal/protocol`, separate from application versions. Bump them for breaking protocol changes.
Nodes reject a mismatched `X-Dcompose-API-Version` header except on `/health`.

## Build the container image

The image includes both binaries, Docker Compose and the Podman remote client.
It runs `dcompose` by default. For a node, set the command to `dagent`.

```sh
docker build -t ghcr.io/arabcoders/dcompose .
```

To include the offline changelog in a local image, run `bun --cwd=$PWD/frontend/ generate` from a Git checkout
before `docker build`. The Docker build reuses the exported frontend because its context excludes `.git`.
