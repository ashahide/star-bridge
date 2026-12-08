BIN     := bin/starbridge
PKG     := ./cmd/starbridge
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build run test vet fmt fmt-check clean screenshots wiki

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) $(PKG)

run: build
	./$(BIN)

test:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

clean:
	rm -rf bin dist

# Regenerate the README/wiki screenshots from real game screens.
screenshots:
	STARBRIDGE_SHOTS=$(CURDIR)/docs/assets go test ./internal/ui -run TestScreenshots -count=1
	rsvg-convert docs/assets/social-preview.svg -o docs/assets/social-preview.png

# Regenerate the wiki (menu, New game screen and manual, copied from the
# game) into a checkout of the wiki repository: make wiki WIKI=../star-bridge.wiki
WIKI ?= ../star-bridge.wiki
wiki:
	STARBRIDGE_WIKI=$(abspath $(WIKI)) go test ./internal/ui -run TestWiki -count=1 -v | grep wrote
