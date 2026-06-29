.PHONY: build build-linux build-all clean run

BINARY=config-editor
VERSION=1.0.0

build:
	go build -ldflags="-s -w" -o $(BINARY) .

build-linux:
	GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o $(BINARY)-linux-amd64 .

build-all:
	GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o $(BINARY)-linux-amd64 .
	GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o $(BINARY)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o $(BINARY)-darwin-arm64 .

run:
	go run . -port 8080 -user admin -pass admin123 -root /opt/config/afx/ts

clean:
	rm -f $(BINARY) $(BINARY)-*
