# Multi-stage build. No cgo: the only dependency is pure Go, so the runtime image
# needs no toolchain and the binary is static.
FROM golang:1.24-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/app .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 1001 app \
 && mkdir -p /data && chown app:app /data

WORKDIR /app
COPY --from=build /out/app /app/app

# A named volume is mounted here by Compose; the directory must exist and be
# writable by the app user so SQLite can create its database file.
VOLUME ["/data"]

USER app
EXPOSE 8080
ENTRYPOINT ["/app/app"]
