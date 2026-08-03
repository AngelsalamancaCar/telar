BINARY := telar
DIST   := dist

PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

.PHONY: ui build dist clean

# Bundles web/src into internal/server/web/app.js (esbuild) and refreshes
# internal/server/web/vendor/ from the pinned copies in web/vendor/. Output
# is committed, so plain `go build ./...` never needs this target.
ui:
	cd web && npm install && npm run build

build: ui
	go build -o $(BINARY) ./cmd/telar

# Cross-compiles one static binary per entry in PLATFORMS into dist/,
# named telar-<os>-<arch> (telar-windows-amd64.exe on Windows). No CGO
# (modernc.org/sqlite is pure Go), so this needs no cross-toolchain.
dist: ui
	@mkdir -p $(DIST)
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		out=$(DIST)/$(BINARY)-$$os-$$arch; \
		[ "$$os" = "windows" ] && out=$$out.exe; \
		echo "building $$out"; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build -o $$out ./cmd/telar; \
	done

clean:
	rm -rf $(DIST) $(BINARY)
