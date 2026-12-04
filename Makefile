VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test dist clean

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o webded .

test:
	go vet ./...
	go test ./...

# Статические бинарники для Linux (сервер может быть слабым — собирайте здесь).
dist:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/webded-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/webded-linux-arm64 .
	cd dist && shasum -a 256 webded-linux-* > SHA256SUMS

clean:
	rm -rf webded dist
