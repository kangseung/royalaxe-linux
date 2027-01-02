VERSION ?= 0.10.0
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: test vet build linux-amd64 linux-arm64 clean

test:
	go test ./...

vet:
	go vet ./...

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o dist/royalaxe ./cmd/royalaxe

linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/royalaxe-linux-amd64 ./cmd/royalaxe

linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/royalaxe-linux-arm64 ./cmd/royalaxe

clean:
	go clean
	rm -rf dist
