FROM golang:1.24-alpine AS gobuild
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/stremio-web-gate .

FROM alpine:3.21 AS fetch
ARG STREMIO_WEB_VERSION=6.3.3
RUN apk add --no-cache curl unzip python3
RUN curl -fsSL "https://github.com/Stremio/stremio-web/releases/download/v${STREMIO_WEB_VERSION}/stremio-web.zip" -o /tmp/stremio-web.zip \
    && mkdir -p /usr/share/nginx/html \
    && unzip -q /tmp/stremio-web.zip -d /tmp/extract \
    && cp -a /tmp/extract/build/. /usr/share/nginx/html/ \
    && rm -rf /tmp/stremio-web.zip /tmp/extract
COPY inject.py /tmp/inject.py
RUN python3 /tmp/inject.py && rm -f /tmp/inject.py

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=gobuild /out/stremio-web-gate /usr/local/bin/stremio-web-gate
COPY --from=fetch /usr/share/nginx/html /usr/share/nginx/html
EXPOSE 11470 11472
ENTRYPOINT ["/usr/local/bin/stremio-web-gate"]
