FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/adguard-vpn-ui .

FROM debian:bookworm-slim
ARG ADGUARD_VERSION=1.9.4
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates \
      curl \
      bsdutils \
      iproute2 \
      iptables \
      procps \
    && rm -rf /var/lib/apt/lists/*

RUN curl -fsSL "https://github.com/AdguardTeam/AdGuardVPNCLI/releases/download/v${ADGUARD_VERSION}/adguardvpn-cli-${ADGUARD_VERSION}-linux-x86_64.tar.gz" \
      -o /tmp/adguardvpn.tar.gz \
    && mkdir -p /tmp/agv /opt/adguardvpn_cli \
    && tar -xzf /tmp/adguardvpn.tar.gz -C /tmp/agv \
    && BIN_DIR=$(dirname "$(find /tmp/agv -maxdepth 3 -type f -name adguardvpn-cli | head -n 1)") \
    && cp -a "${BIN_DIR}/." /opt/adguardvpn_cli/ \
    && ln -sf /opt/adguardvpn_cli/adguardvpn-cli /usr/local/bin/adguardvpn-cli \
    && chmod +x /opt/adguardvpn_cli/adguardvpn-cli \
    && /usr/local/bin/adguardvpn-cli --version \
    && rm -rf /tmp/adguardvpn.tar.gz /tmp/agv

COPY --from=build /out/adguard-vpn-ui /usr/local/bin/adguard-vpn-ui

ENV HOME=/data \
    XDG_DATA_HOME=/data/.local/share \
    XDG_CONFIG_HOME=/data/.config \
    PORT=7702 \
    ADGUARD_MODE=SOCKS \
    ADGUARD_SOCKS_PORT=1081 \
    ADGUARD_PROTOCOL=auto \
    ADGUARD_TUN_ROUTING_MODE=AUTO

EXPOSE 7702 1081
ENTRYPOINT ["/bin/sh", "-c", "mkdir -p /data/.local/share /data/.config && if [ ! -s /data/machine-id ]; then od -An -tx1 -N16 /dev/urandom | tr -d ' \n' > /data/machine-id; fi && cp /data/machine-id /etc/machine-id && exec /usr/local/bin/adguard-vpn-ui"]
