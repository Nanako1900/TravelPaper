FROM golang:1.26.12-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN CGO_ENABLED=0 go build -trimpath -o /out/travelpaper ./cmd/travelpaper
RUN mkdir -p /data/.local/attachments && chmod 0700 /data/.local/attachments

FROM scratch
WORKDIR /data
COPY --from=builder --chown=65532:65532 /data/.local /data/.local
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /out/travelpaper /travelpaper
USER 65532:65532
ENTRYPOINT ["/travelpaper"]
