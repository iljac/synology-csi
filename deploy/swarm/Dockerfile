# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=secret,id=swarm_build_ca \
    if [ -r /run/secrets/swarm_build_ca ]; then export SSL_CERT_FILE=/run/secrets/swarm_build_ca; fi \
    && go mod download
COPY main.go ./
COPY pkg ./pkg
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w" -o /out/synology-csi-driver .

FROM alpine:3.23 AS target-alpine

# Install target packages with the builder's native apk. NFSv4.1 uses the
# mount helper and kernel client without running the package's service scripts.
FROM --platform=$BUILDPLATFORM alpine:3.23 AS runtime
COPY --from=target-alpine / /rootfs/
ARG TARGETARCH
RUN --mount=type=secret,id=swarm_build_ca \
    if [ -r /run/secrets/swarm_build_ca ]; then export SSL_CERT_FILE=/run/secrets/swarm_build_ca; fi \
    && case "$TARGETARCH" in amd64) arch=x86_64 ;; arm64) arch=aarch64 ;; *) exit 1 ;; esac \
    && apk --root /rootfs --arch "$arch" --no-scripts add --no-cache nfs-utils mount umount \
    && mkdir -p /rootfs/data/published /rootfs/etc/synology /rootfs/run/docker/plugins

FROM scratch
COPY --from=runtime /rootfs/ /
COPY --from=build /out/synology-csi-driver /usr/local/bin/
COPY deploy/swarm/entrypoint.sh /usr/local/bin/synology-csi-swarm
COPY LICENSE /licenses/LICENSE
