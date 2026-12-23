.PHONY: build test install install-all

build:
	go build -ldflags "-X github.com/idfedorov09/stepik-cli/internal/cli.Version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o bin/stepik ./cmd/stepik

test:
	go vet ./... && go test ./...

install:
	go install ./cmd/stepik

# бинарник в ~/.local/bin + автодополнение bash + skill для агента
install-all:
	GOBIN=$$HOME/.local/bin go install -ldflags "-X github.com/idfedorov09/stepik-cli/internal/cli.Version=$$(git describe --tags --always)" ./cmd/stepik
	mkdir -p $$HOME/.local/share/bash-completion/completions
	$$HOME/.local/bin/stepik completion bash > $$HOME/.local/share/bash-completion/completions/stepik
	$$HOME/.local/bin/stepik skill install
