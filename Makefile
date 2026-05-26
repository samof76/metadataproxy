BINARY := metadataproxy
GOFLAGS := -trimpath -ldflags="-s -w"

.PHONY: build test lint fmt clean docker

build:
	go build $(GOFLAGS) -o bin/$(BINARY) ./cmd/metadataproxy

test:
	go test ./...

lint:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -rf bin/

docker:
	docker build -t metadataproxy .
