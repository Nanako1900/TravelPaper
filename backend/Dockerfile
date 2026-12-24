FROM node:22-bookworm-slim AS frontend
WORKDIR /app
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY frontend/index.html frontend/tsconfig*.json frontend/vite.config.ts frontend/eslint.config.js ./
COPY frontend/public ./public
COPY frontend/src ./src
RUN VITE_MOCK=off npm run build

FROM golang:1.26.12-alpine AS builder
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/cmd ./cmd
COPY backend/internal ./internal
COPY backend/migrations ./migrations
ARG SITE_COMMIT=unknown
RUN case "$SITE_COMMIT" in *[!0-9a-f]*) SITE_COMMIT=unknown ;; esac; \
    CGO_ENABLED=0 go build -tags noasm -trimpath \
    -ldflags="-X github.com/Nanako1900/TravelPaper/backend/internal/server.buildCommit=$SITE_COMMIT" \
    -o /out/travelpaper ./cmd/travelpaper
RUN mkdir -p /data/.local/attachments && chmod 0700 /data/.local/attachments

FROM scratch
WORKDIR /data
COPY --from=builder --chown=65532:65532 /data/.local /data/.local
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /out/travelpaper /travelpaper
COPY --from=frontend /app/dist/ /site/
ENV STATIC_DIR=/site LISTEN_ADDR=0.0.0.0:8080
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=70s --retries=3 CMD ["/travelpaper", "healthcheck"]
ENTRYPOINT ["/travelpaper"]
CMD ["deploy"]
