FROM golang:1.23-alpine AS build
RUN apk add --no-cache curl tar
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/devdeck . && \
    mkdir -p /out/novnc && \
    curl -fsSL "https://github.com/novnc/noVNC/archive/refs/tags/v1.5.0.tar.gz" \
      | tar -xz -C /out/novnc --strip-components=1

FROM archlinux:latest

ENV HOME=/home/coder \
    LANG=C.UTF-8 \
    TZ=UTC \
    TERM=xterm-256color \
    PORT=7690 \
    DATA_DIR=/data \
    DISPLAY=:1

RUN ln -snf /usr/share/zoneinfo/$TZ /etc/localtime && echo $TZ > /etc/timezone && \
    pacman -Syu --noconfirm && \
    pacman -S --noconfirm --needed \
      base-devel \
      git \
      curl \
      tmux \
      neovim \
      ripgrep \
      fd \
      jq \
      unzip \
      openssh \
      ttyd \
      xorg-server-xvfb \
      openbox \
      x11vnc \
      xterm && \
    pacman -Scc --noconfirm && \
    groupadd -g 1000 coder && \
    useradd -m -u 1000 -g 1000 -s /bin/bash coder && \
    echo "coder ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/coder && \
    mkdir -p /data && chown 1000:1000 /data

COPY --from=build /out/devdeck /usr/local/bin/devdeck
COPY --from=build /out/novnc /usr/share/novnc

USER 1000:1000
WORKDIR /home/coder

EXPOSE 7690

CMD ["devdeck"]
