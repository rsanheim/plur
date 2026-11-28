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

FROM ${MISE_IMAGE} AS coordinator
USER root
ENV MISE_RUBY_COMPILE=false
RUN mise install-into ruby@3.4.13 /opt/corpus-ruby

FROM ${MISE_IMAGE} AS runtime
USER root
ARG TARGETARCH
ARG HYPERFINE_VERSION=1.19.0
# Mastodon builds ICU and IDN extensions. RuboCop starts a server and inspects it with ps.
# Active Support tests use legacy zone identifiers such as US/Eastern.
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential default-libmysqlclient-dev libffi-dev libicu-dev libidn-dev libpq-dev libreadline-dev libsqlite3-dev libssl-dev libvips-dev \
    libxml2-dev libyaml-dev patch pkg-config procps tzdata tzdata-legacy xz-utils zlib1g-dev \
    && rm -rf /var/lib/apt/lists/*
# Rails SQL dumps need psql, Rugged builds with CMake, and Mastodon uses ffmpeg.
RUN apt-get update && apt-get install -y --no-install-recommends cmake ffmpeg postgresql-client \
    && rm -rf /var/lib/apt/lists/*
# Action Pack preloads Selenium drivers for Chromium and Firefox, including on arm64.
RUN apt-get update && apt-get install -y --no-install-recommends chromium chromium-driver firefox-esr \
    && rm -rf /var/lib/apt/lists/*
# Alonetone detects upload MIME types and extracts MP3 waveforms.
RUN case "$TARGETARCH" in \
    amd64) checksum=4208706c6ae5ffb5761dddf8294eaf648c7ba9fb4d6fc6ec9f021d1bb109ea6e ;; \
    arm64) checksum=9c7ef10c97ef86422192583ac108d66d1a7ee6f29f049b28a3bb7f88b67ec0d1 ;; \
    *) exit 1 ;; \
    esac \
    && curl -fsSLo /tmp/audiowaveform.deb "https://github.com/bbc/audiowaveform/releases/download/1.10.2/audiowaveform_1.10.2-1-13_${TARGETARCH}.deb" \
    && echo "$checksum  /tmp/audiowaveform.deb" | sha256sum -c - \
    && apt-get update && apt-get install -y --no-install-recommends file /tmp/audiowaveform.deb \
    && rm -rf /var/lib/apt/lists/* /tmp/audiowaveform.deb
RUN case "$TARGETARCH" in amd64) arch=x86_64 ;; arm64) arch=aarch64 ;; *) exit 1 ;; esac \
    && name="hyperfine-v${HYPERFINE_VERSION}-${arch}-unknown-linux-gnu" \
    && curl -fsSLo /tmp/hyperfine.tar.gz "https://github.com/sharkdp/hyperfine/releases/download/v${HYPERFINE_VERSION}/${name}.tar.gz" \
    && tar -xzf /tmp/hyperfine.tar.gz -C /tmp \
    && install "/tmp/${name}/hyperfine" /usr/local/bin/hyperfine \
    && rm -rf "/tmp/${name}" /tmp/hyperfine.tar.gz
RUN install -d -m 1777 /mise /mise/cache /mise/config /mise/installs /mise/shims /bundle /home/corpus
# Keep the exact Docker seccomp base for the opt-in Chromium profile renderer.
ADD --checksum=sha256:536529b665dd0972c37bfb569f5d4ac8a53592e7b00752bc39ff063ca9864c74 \
    https://raw.githubusercontent.com/moby/moby/8af9fe3a36bab3e039862a2ab1cef1880c9b4d03/vendor/github.com/moby/profiles/seccomp/default.json \
    /opt/plur/share/moby-seccomp.json
RUN chmod 0444 /opt/plur/share/moby-seccomp.json
COPY --from=coordinator /opt/corpus-ruby /opt/corpus-ruby
COPY --from=build /out/plur /opt/plur/bin/plur
ENV MISE_RUBY_COMPILE=false LANG=C.UTF-8 HOME=/home/corpus PATH=/opt/plur/bin:/mise/yarn/bin:$PATH
