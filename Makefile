# Build lenvps cho macOS, Linux, Windows (amd64, arm64).
# Bản phát hành build bằng module mật mã FIPS 140-3 của Go (GOFIPS140=v1.0.0, CLAUDE.md).

VERSION    ?= dev
COMMIT     ?= $(shell git rev-parse --verify -q HEAD 2>/dev/null)
# Khoá công khai Ed25519 (base64) để `lenvps upgrade` kiểm chữ ký. Trống: upgrade báo chưa hỗ trợ.
RELEASE_PUBKEYS ?=
GOFIPS140  ?= v1.0.0
DIST       ?= dist
PLATFORMS  := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64

PKG     := github.com/lenvps/cli/internal
LDFLAGS := -s -w -X $(PKG)/buildinfo.Version=$(VERSION) -X $(PKG)/buildinfo.Commit=$(COMMIT) \
           -X $(PKG)/selfupdate.PublicKeys=$(RELEASE_PUBKEYS)
GO      := GOWORK=off CGO_ENABLED=0 GOFIPS140=$(GOFIPS140) go

.PHONY: build check test release manifest clean

build: ## build cho máy đang dùng
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/lenvps .

check: ## gofmt, vet, test
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	GOWORK=off go vet ./...
	GOWORK=off go test ./...

test:
	GOWORK=off go test ./...

release: clean ## build mọi nền tảng vào dist/
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		echo "build $$os/$$arch"; \
		GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" \
			-o $(DIST)/lenvps-$$os-$$arch$$ext . || exit 1; \
	done

manifest: ## sinh dist/manifest.json (ký bằng SIGN_KEY=<file PEM Ed25519> nếu có)
	GOWORK=off go run ./scripts/manifest -dist $(DIST) -version $(VERSION) $(if $(SIGN_KEY),-sign-key $(SIGN_KEY))

clean:
	rm -rf $(DIST)
