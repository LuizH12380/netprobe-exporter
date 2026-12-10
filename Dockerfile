# syntax=docker/dockerfile:1

# Etapa de build: binário estático, sem CGO.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/netprobe-exporter ./cmd/netprobe-exporter

# Etapa final: distroless estática (sem shell), usuário não-root.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/netprobe-exporter /netprobe-exporter
COPY deploy/netprobe.yml /etc/netprobe/netprobe.yml
USER nonroot:nonroot
EXPOSE 9115
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD ["/netprobe-exporter", "-healthcheck"]
ENTRYPOINT ["/netprobe-exporter"]
CMD ["-config", "/etc/netprobe/netprobe.yml"]
