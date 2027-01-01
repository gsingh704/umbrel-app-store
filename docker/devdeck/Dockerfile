FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/devdeck .

FROM docker:27-cli
WORKDIR /app
COPY --from=build /out/devdeck /usr/local/bin/devdeck
COPY data/templates /app/data/templates

ENV PORT=7690 \
    DATA_DIR=/data \
    MOCK_DOCKER=0

EXPOSE 7690
CMD ["sh", "-c", "mkdir -p /data/templates /data/workspaces && [ -z \"$(ls -A /data/templates 2>/dev/null)\" ] && cp -rn /app/data/templates/* /data/templates/ || true; exec devdeck"]
