FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/devdeck .

FROM archlinux:latest

ENV HOME=/home/coder \
    LANG=C.UTF-8 \
    TZ=UTC \
    TERM=xterm-256color \
    PORT=7690 \
    DATA_DIR=/data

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
      ttyd && \
    pacman -Scc --noconfirm && \
    groupadd -g 1000 coder && \
    useradd -m -u 1000 -g 1000 -s /bin/bash coder && \
    echo "coder ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/coder && \
    mkdir -p /data && chown 1000:1000 /data

COPY --from=build /out/devdeck /usr/local/bin/devdeck

USER 1000:1000
WORKDIR /home/coder

EXPOSE 7690

CMD ["devdeck"]
