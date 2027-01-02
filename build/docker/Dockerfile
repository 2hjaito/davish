# Davish for a browser on this computer (ADR 0061). Build from the repo root:
#   docker build -f build/docker/Dockerfile -t davish-web:dev .
# Run with the port on 127.0.0.1 only; whoever reaches it can reach your servers:
#   docker run --rm -p 127.0.0.1:8787:8787 -v davish-data:/data davish-web:dev
FROM --platform=$BUILDPLATFORM node:26.15.1-alpine AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY wails.json /src/
COPY frontend/ ./
# The image is updated by pulling a new one, so the page offers no update.
RUN DAVISH_STORE=docker npm run build:web

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.buildVersion=$VERSION" -o /out/davish-web ./cmd/davish-web \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go /out/davish-web /usr/local/bin/davish-web
COPY --from=web /src/frontend/dist-web /usr/share/davish-web
COPY --from=go --chown=nonroot:nonroot /out/data /data
ENV HOME=/data XDG_CONFIG_HOME=/data/config XDG_CACHE_HOME=/data/cache
VOLUME /data
EXPOSE 8787
HEALTHCHECK --interval=30s --timeout=4s CMD ["davish-web", "-health"]
ENTRYPOINT ["davish-web"]
CMD ["-listen", "0.0.0.0:8787", "-assets", "/usr/share/davish-web"]
