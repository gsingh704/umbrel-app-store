FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/rivulet-vpn-tunnel .

FROM debian:bookworm-slim
ARG ADGUARD_VERSION=1.9.4
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates \
      curl \
      gnupg \
      lsb-release \
      dbus \
      iproute2 \
      iptables \
      procps \
      bsdutils \
    && curl -fsSL https://pkg.cloudflareclient.com/pubkey.gpg \
         | gpg --yes --dearmor -o /usr/share/keyrings/cloudflare-warp-archive-keyring.gpg \
    && echo "deb [signed-by=/usr/share/keyrings/cloudflare-warp-archive-keyring.gpg] https://pkg.cloudflareclient.com/ bookworm main" \
         > /etc/apt/sources.list.d/cloudflare-client.list \
    && apt-get update && apt-get install -y --no-install-recommends cloudflare-warp \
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

# Match rivulet-engine's UID 1000 so iptables --uid-owner 1000 kill switch covers it exactly
RUN groupadd -g 1000 rivulet && useradd -u 1000 -g 1000 -M -s /bin/sh rivulet

COPY --from=build /out/rivulet-vpn-tunnel /usr/local/bin/rivulet-vpn-tunnel

ENV HOME=/data/adguard \
    XDG_DATA_HOME=/data/adguard/.local/share \
    XDG_CONFIG_HOME=/data/adguard/.config \
    PORT=7703

EXPOSE 7703 11470 12470 11471
ENTRYPOINT ["/bin/sh", "-c", "mkdir -p /data/adguard/.local/share /data/adguard/.config /data/warp && rm -rf /var/lib/cloudflare-warp && ln -s /data/warp /var/lib/cloudflare-warp && if [ ! -s /data/machine-id ]; then od -An -tx1 -N16 /dev/urandom | tr -d ' \n' > /data/machine-id; fi && cp /data/machine-id /etc/machine-id && exec /usr/local/bin/rivulet-vpn-tunnel"]
