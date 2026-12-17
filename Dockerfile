ARG BINARY_SOURCE=build

FROM --platform=$BUILDPLATFORM oven/bun:1.4.4 AS frontend
WORKDIR /src
COPY frontend/ ./frontend/
ARG VERSION=dev
ARG COMMIT_SHA
ARG BUILD_DATE
ARG BRANCH
ARG BUILD_REPO_URL
RUN if [ -n "$BUILD_REPO_URL" ] || [ ! -f frontend/exported/index.html ]; then \
      bun --cwd=$PWD/frontend/ install --frozen-lockfile && \
      DCOMPOSE_BUILD_REPO_URL="$BUILD_REPO_URL" \
      NUXT_PUBLIC_VERSION="$VERSION" NUXT_PUBLIC_COMMIT_SHA="${COMMIT_SHA:-unknown}" \
      NUXT_PUBLIC_BUILD_DATE="${BUILD_DATE:-unknown}" NUXT_PUBLIC_BRANCH="${BRANCH:-unknown}" \
      bun --cwd=$PWD/frontend/ generate; \
    fi

FROM --platform=$BUILDPLATFORM golang:1.27.3 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/frontend/exported ./frontend/exported
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT_SHA
ARG BUILD_DATE
ARG BRANCH
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}

RUN go build -tags embed -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /dcompose ./cmd/dcompose \
    && agent=github.com/arabcoders/dcompose/internal/agent \
    && go build -trimpath -ldflags="-s -w -X main.version=${VERSION} -X $agent.commitSHA=$COMMIT_SHA -X $agent.buildDate=$BUILD_DATE -X $agent.buildBranch=$BRANCH" -o /dagent ./cmd/dagent

FROM scratch AS prebuilt
COPY binaries/dcompose binaries/dagent /

FROM ${BINARY_SOURCE} AS binaries

FROM docker:28-cli
RUN apk add --no-cache busybox-static podman-remote \
    && ln -s /usr/bin/podman-remote /usr/local/bin/podman
COPY --from=binaries /dcompose /dagent /usr/local/bin/
ENV DCOMPOSE_CONFIG_DIR=/config
ENV XDG_CACHE_HOME=/cache
EXPOSE 8080 9077
ENTRYPOINT []
CMD ["dcompose"]
