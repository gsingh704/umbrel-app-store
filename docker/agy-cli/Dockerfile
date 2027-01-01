FROM debian:trixie-slim

ARG TTYD_VERSION=1.7.7

ENV DEBIAN_FRONTEND=noninteractive \
    HOME=/home/coder \
    TERM=xterm-256color \
    LANG=C.UTF-8

RUN apt-get update && apt-get install -y --no-install-recommends \
      bash \
      ca-certificates \
      curl \
      git \
      jq \
      less \
      nano \
      openssh-client \
      procps \
      tmux \
      unzip \
    && rm -rf /var/lib/apt/lists/* \
    && curl -fsSL "https://github.com/tsl0922/ttyd/releases/download/${TTYD_VERSION}/ttyd.x86_64" \
       -o /usr/local/bin/ttyd \
    && chmod +x /usr/local/bin/ttyd \
    && groupadd -g 1000 coder \
    && useradd -m -u 1000 -g 1000 -s /bin/bash coder

COPY --chmod=0755 start-shell.sh /usr/local/bin/start-shell.sh

USER 1000:1000
WORKDIR /home/coder

EXPOSE 7681

CMD ["ttyd", "-W", "-p", "7681", "-t", "titleFixed=agy CLI", "-t", "fontSize=15", "-t", "disableLeaveAlert=true", "/usr/local/bin/start-shell.sh"]
