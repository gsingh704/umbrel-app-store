FROM ubuntu:24.04

ARG TTYD_VERSION=1.7.7
ENV DEBIAN_FRONTEND=noninteractive \
    HOME=/home/coder \
    TERM=xterm-256color \
    LANG=C.UTF-8

RUN apt-get update && apt-get install -y --no-install-recommends \
      build-essential \
      ca-certificates \
      git \
      curl \
      tmux \
      jq \
      unzip \
      openssh-client \
      nano && \
    rm -rf /var/lib/apt/lists/* && \
    curl -fsSL "https://github.com/tsl0922/ttyd/releases/download/${TTYD_VERSION}/ttyd.x86_64" \
      -o /usr/local/bin/ttyd && \
    chmod +x /usr/local/bin/ttyd && \
    groupadd -g 1000 coder 2>/dev/null || true && \
    useradd -m -u 1000 -g 1000 -s /bin/bash coder 2>/dev/null || true

USER 1000:1000
WORKDIR /home/coder

EXPOSE 7710

CMD ["ttyd", "-W", "-p", "7710", "-t", "titleFixed=Ubuntu Dev", "-t", "fontSize=15", "/bin/bash"]
