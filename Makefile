.PHONY: build test install

build:
	go build -ldflags "-X github.com/idfedorov09/stepik-cli/internal/cli.Version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o bin/stepik ./cmd/stepik

test:
	go vet ./... && go test ./...

install:
	go install ./cmd/stepik
