ARG MISE_IMAGE=ghcr.io/jdx/mise:2026.10.4-debian
FROM ${MISE_IMAGE} AS build
USER root
WORKDIR /build
COPY go.mod go.sum ./
RUN mise install "go@$(awk '$1 == "go" { print $2 }' go.mod)"
RUN mise exec "go@$(awk '$1 == "go" { print $2 }' go.mod)" -- go mod download
COPY . .
ARG PLUR_REV=unknown
RUN CGO_ENABLED=0 mise exec "go@$(awk '$1 == "go" { print $2 }' go.mod)" -- \
    go build -ldflags="-X github.com/rsanheim/plur/internal/buildinfo.Commit=$PLUR_REV" -mod=readonly -trimpath -buildvcs=false -o /out/plur .

FROM ${MISE_IMAGE} AS runtime
USER root
ARG TARGETARCH
ARG HYPERFINE_VERSION=1.19.0
# Mastodon builds ICU and IDN extensions. RuboCop starts a server and inspects it with ps.
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential default-libmysqlclient-dev libffi-dev libicu-dev libidn-dev libpq-dev libreadline-dev libsqlite3-dev libssl-dev libvips-dev \
    libxml2-dev libyaml-dev patch pkg-config procps ruby tzdata xz-utils zlib1g-dev \
    && rm -rf /var/lib/apt/lists/*
RUN case "$TARGETARCH" in amd64) arch=x86_64 ;; arm64) arch=aarch64 ;; *) exit 1 ;; esac \
    && name="hyperfine-v${HYPERFINE_VERSION}-${arch}-unknown-linux-gnu" \
    && curl -fsSLo /tmp/hyperfine.tar.gz "https://github.com/sharkdp/hyperfine/releases/download/v${HYPERFINE_VERSION}/${name}.tar.gz" \
    && tar -xzf /tmp/hyperfine.tar.gz -C /tmp \
    && install "/tmp/${name}/hyperfine" /usr/local/bin/hyperfine \
    && rm -rf "/tmp/${name}" /tmp/hyperfine.tar.gz
RUN install -d -m 1777 /mise /mise/cache /mise/config /mise/installs /mise/shims /bundle /home/corpus
COPY --from=build /out/plur /opt/plur/bin/plur
ENV MISE_RUBY_COMPILE=false LANG=C.UTF-8 HOME=/home/corpus PATH=/opt/plur/bin:/mise/yarn/bin:$PATH
