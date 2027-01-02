FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/warp-ui .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=build /out/warp-ui /usr/local/bin/warp-ui
USER 1000:1000
EXPOSE 7701
ENTRYPOINT ["/usr/local/bin/warp-ui"]
