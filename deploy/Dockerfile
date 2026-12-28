# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY data/ data/
ARG VERSION=0.1.0-dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/server ./cmd/server \
 && mkdir -p /out/pb_data /out/download \
 && export CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
 && go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/download/agent.exe ./cmd/agent \
 && go build -trimpath -ldflags "-s -w -X main.version=$VERSION -H=windowsgui -X main.defaultCommand=tray" -o /out/download/MotorTownFleetAgent.exe ./cmd/agent \
 && cd /out/download && sha256sum *.exe > SHA256SUMS

# No shell and no package manager. The process runs as UID 65532.
FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.source="https://github.com/oldbear24/motortown-control" \
      org.opencontainers.image.title="Motor Town Fleet Manager"
WORKDIR /app
COPY --from=server /out/server /app/server
COPY --from=server --chown=65532:65532 /out/pb_data /app/pb_data
COPY --from=web /src/dist /app/web
COPY --from=server /out/download /app/web/download
ENV APP_HTTP_ADDR=0.0.0.0:8090 PB_DATA_DIR=/app/pb_data APP_PUBLIC_DIR=/app/web
VOLUME /app/pb_data
EXPOSE 8090
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/app/server", "healthcheck"]
ENTRYPOINT ["/app/server"]
CMD ["serve"]
