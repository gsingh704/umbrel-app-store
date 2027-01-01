FROM debian:trixie-slim

ARG TTYD_VERSION=1.7.7

ENV DEBIAN_FRONTEND=noninteractive \
    HOME=/home/coder \
    TERM=xterm-256color \
    LANG=C.UTF-8 \
    ANDROID_HOME=/home/coder/android \
    ANDROID_SDK_ROOT=/home/coder/android \
    JAVA_HOME=/usr/lib/jvm/java-21-openjdk-amd64

RUN apt-get update && apt-get install -y --no-install-recommends \
      adb \
      bash \
      ca-certificates \
      curl \
      fastboot \
      git \
      jq \
      less \
      nano \
      openjdk-21-jdk-headless \
      openssh-client \
      procps \
      tmux \
      unzip \
      zip \
    && rm -rf /var/lib/apt/lists/* \
    && curl -fsSL "https://github.com/tsl0922/ttyd/releases/download/${TTYD_VERSION}/ttyd.x86_64" \
       -o /usr/local/bin/ttyd \
    && chmod +x /usr/local/bin/ttyd \
    && groupadd -g 1000 coder \
    && useradd -m -u 1000 -g 1000 -s /bin/bash coder

COPY --chmod=0755 start-shell.sh /usr/local/bin/start-shell.sh

USER 1000:1000
WORKDIR /home/coder

EXPOSE 7682

CMD ["ttyd", "-W", "-p", "7682", "-t", "titleFixed=Android Tools", "-t", "fontSize=15", "-t", "disableLeaveAlert=true", "/usr/local/bin/start-shell.sh"]
