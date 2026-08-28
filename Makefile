.PHONY: build build-linux build-all clean run run-local test vet fmt tidy docker

BINARY=config-editor
VERSION?=2.0.0
COMMIT?=$(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_TIME?=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS=-s -w \
	-X 'config-editor/internal/version.Version=$(VERSION)' \
	-X 'config-editor/internal/version.Commit=$(COMMIT)' \
	-X 'config-editor/internal/version.BuildTime=$(BUILD_TIME)'

build:
	go build -ldflags="$(LDFLAGS)" -o $(BINARY) .

build-linux:
	GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o $(BINARY)-linux-amd64 .

build-all:
	GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o $(BINARY)-linux-amd64 .
	GOOS=darwin GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o $(BINARY)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o $(BINARY)-darwin-arm64 .

run:
	go run . -port 8080 -user admin -pass admin123 gfx_dev=/Users/wushiyan/Downloads/wsy/gfx_dev_log/ts_configs gfx_prod=/Users/wushiyan/Downloads/wsy/gfx_prod_log

# Local dev with throwaway root and localhost bind.
run-local:
	@mkdir -p /tmp/cfgedit-test && echo "hello: world" > /tmp/cfgedit-test/sample.yaml
	go run . -host 127.0.0.1 -port 8080 -user admin -pass admin123 demo=/tmp/cfgedit-test

test:
	go test -race -count=1 ./...

test-cover:
	go test -race -cover -count=1 ./...

vet:
	go vet ./...

fmt:
	gofmt -s -w .

tidy:
	go mod tidy

fuzz:
	go test -fuzz=FuzzResolvePath -fuzztime=30s ./internal/app

docker:
	docker build -t config-editor:$(VERSION) .

clean:
	rm -f $(BINARY) $(BINARY)-*
