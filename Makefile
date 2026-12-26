BINARY  := nbtui
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

# Platforms to cross-build for `make release`.
PLATFORMS := \
	linux/amd64 linux/arm64 \
	darwin/amd64 darwin/arm64 \
	windows/amd64 windows/arm64

# One target per platform, so `make -j3 release` builds several at once.
RELEASE_TARGETS := $(addprefix release-,$(subst /,_,$(PLATFORMS)))
RELEASE_FILES   := $(foreach p,$(subst /,_,$(PLATFORMS)),$(BINARY)_$(p)$(if $(filter windows_%,$(p)),.exe))

.PHONY: all build run web test vet tidy clean release $(RELEASE_TARGETS)

all: build

build: ## build the binary for the host platform into bin/
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) .

run: ## build and run
	go run .

web: ## build and open the graphical UI
	go run . --web

test: ## run unit tests
	go test ./...

vet: ## go vet
	go vet ./...

tidy: ## sync go.mod/go.sum
	go mod tidy

clean:
	rm -rf bin dist

release: $(RELEASE_TARGETS) ## cross-compile static binaries and checksums into dist/
	@cd dist && if command -v sha256sum >/dev/null; then sha256sum $(RELEASE_FILES); \
		else shasum -a 256 $(RELEASE_FILES); fi > checksums.txt
	@echo "done -> dist/ ($(VERSION))"

$(RELEASE_TARGETS): release-%:
	@mkdir -p dist
	@os=$(word 1,$(subst _, ,$*)); arch=$(word 2,$(subst _, ,$*)); \
	out="dist/$(BINARY)_$*$(if $(filter windows_%,$*),.exe)"; \
	echo "building $$out"; \
	CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o $$out .
