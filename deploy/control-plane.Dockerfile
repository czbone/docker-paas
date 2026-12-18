FROM golang:1.27.2-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY db ./db
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/control-plane ./cmd/control-plane

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/control-plane /usr/local/bin/control-plane
RUN mkdir -p /etc/traefik/dynamic && chown nobody:nogroup /etc/traefik/dynamic
USER nobody
EXPOSE 8080
ENTRYPOINT ["control-plane"]
