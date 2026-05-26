FROM golang:1.24-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /metadataproxy ./cmd/metadataproxy

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /metadataproxy /metadataproxy

EXPOSE 8000
VOLUME ["/var/run/docker.sock"]

ENTRYPOINT ["/metadataproxy"]
