FROM golang:1.23-alpine AS build
RUN apk add --no-cache curl tar
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go test ./... && \
    CGO_ENABLED=0 GOOS=linux go build -o /out/devdeck-nix . && \
    mkdir -p /out/novnc && \
    curl -fsSL "https://github.com/novnc/noVNC/archive/refs/tags/v1.5.0.tar.gz" \
      | tar -xz -C /out/novnc --strip-components=1 && \
    curl -fsSL "https://github.com/tsl0922/ttyd/releases/download/1.7.7/ttyd.x86_64" \
      -o /out/ttyd && chmod +x /out/ttyd

FROM debian:bookworm-slim

ENV DEBIAN_FRONTEND=noninteractive \
    HOME=/home/coder \
    LANG=C.UTF-8 \
    TZ=UTC \
    TERM=xterm-256color \
    PORT=7691 \
    DATA_DIR=/data \
    DISPLAY=:1

RUN ln -snf /usr/share/zoneinfo/$TZ /etc/localtime && echo $TZ > /etc/timezone && \
    apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates \
      curl \
      git \
      jq \
      openssh-client \
      xz-utils \
      sudo \
      procps \
      xvfb \
      openbox \
      x11vnc \
      xterm && \
    rm -rf /var/lib/apt/lists/* && \
    groupadd -g 1000 coder && \
    useradd -m -u 1000 -g 1000 -s /bin/bash coder && \
    echo "coder ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/coder && \
    mkdir -p /data /nix /opt/nix-seed /etc/nix && \
    chown -R 1000:1000 /data /nix /opt/nix-seed && \
    printf 'experimental-features = nix-command flakes\nsandbox = false\nfilter-syscalls = false\nbuild-users-group =\n' > /etc/nix/nix.conf

COPY --from=build /out/devdeck-nix /usr/local/bin/devdeck-nix
COPY --from=build /out/ttyd /usr/local/bin/ttyd
COPY --from=build /out/novnc /usr/share/novnc
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh

USER 1000:1000
WORKDIR /home/coder

# Install single-user Nix and snapshot it to /opt/nix-seed for first-boot volume seeding.
RUN curl -fsSL https://nixos.org/nix/install | sh -s -- --no-daemon && \
    cp -a /nix/. /opt/nix-seed/

ENV PATH="/data/profile/bin:/nix/var/nix/profiles/default/bin:/home/coder/.nix-profile/bin:/home/coder/.local/bin:/usr/local/bin:/usr/bin:/bin"

EXPOSE 7691

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
