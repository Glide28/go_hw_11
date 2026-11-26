FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY gateway/go.mod gateway/go.sum ./gateway/
COPY ledger/go.mod ledger/go.sum ./ledger/
WORKDIR /src/gateway
RUN go mod download
COPY gateway/ ./
COPY ledger/ ../ledger/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM alpine:3.22
RUN adduser -D -H -u 10001 appuser
WORKDIR /app
COPY --from=builder /out/gateway ./gateway
USER appuser
EXPOSE 8080
ENTRYPOINT ["/app/gateway"]
