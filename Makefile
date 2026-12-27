GOFIPS140 ?= v1.26.0
GOFLAGS ?=
BIN ?= bin/bula
# GitHub Windows runners use Git Bash for make recipes.
ifeq ($(OS),Windows_NT)
SHELL := bash
EXE := .exe
endif
# Go's darwin/arm64 linker defaults to macOS 11.0. Wails CGO objects are
# built for a newer SDK, which produces ld warnings unless the versions match.
# Darwin-only CGO version flags. Linux/Windows CI jobs use the else branch.
UNAME_S := $(shell uname -s)
ifeq ($(UNAME_S),Darwin)
MACOSX_DEPLOYMENT_TARGET ?= 13.0
CGO_VERSION_FLAGS = -mmacosx-version-min=$(MACOSX_DEPLOYMENT_TARGET)
LDFLAGS = -checklinkname=0 -extldflags=$(CGO_VERSION_FLAGS)
GOENV = MACOSX_DEPLOYMENT_TARGET=$(MACOSX_DEPLOYMENT_TARGET) \
	CGO_CFLAGS="$(CGO_VERSION_FLAGS)" \
	CGO_LDFLAGS="$(CGO_VERSION_FLAGS)" \
	GOFIPS140=$(GOFIPS140)
else
LDFLAGS = -checklinkname=0
GOENV = GOFIPS140=$(GOFIPS140)
endif

VERSION ?= 0.1.0
APP = dist/Bula.app
DMG = dist/Bula.dmg
BINARY_DARWIN = dist/bula-darwin-arm64
BINARY_LINUX = dist/bula-linux-amd64
BINARY_WINDOWS = dist/bula-windows-amd64.exe
RELEASE_BINS = Bula.dmg bula-darwin-arm64 bula-linux-amd64 bula-windows-amd64.exe

GOFUMPT_VERSION ?= v0.12.0
GOLANGCI_LINT_VERSION ?= v2.16.0
GOVULNCHECK_VERSION ?= v1.11.0
CYCLONEDX_GOMOD_VERSION ?= v1.12.0
TOOLS = $(CURDIR)/bin/tools
GOFUMPT = $(TOOLS)/gofumpt$(EXE)
GOLANGCI_LINT = $(TOOLS)/golangci-lint$(EXE)
GOVULNCHECK = $(TOOLS)/govulncheck$(EXE)
CYCLONEDX_GOMOD = $(TOOLS)/cyclonedx-gomod$(EXE)

.PHONY: build test tidy tidy-check doctor ui app dmg ci release \
	darwin-dist linux-dist windows-dist \
	tools fmt fmt-check vet lint vulncheck hooks checksums release-notes \
	sbom reproducible-check

build:
	$(GOENV) go build -trimpath $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BIN) ./cmd/bula

test:
	$(GOENV) go test -ldflags="$(LDFLAGS)" ./...

vet:
	$(GOENV) go vet ./...

fmt: tools
	$(GOFUMPT) -w .

fmt-check: tools
	@files=$$($(GOFUMPT) -l .); \
	if [ -n "$$files" ]; then \
		echo "$$files"; \
		echo "gofumpt: run make fmt"; \
		exit 1; \
	fi

lint: tools
	$(GOENV) $(GOLANGCI_LINT) run ./...

vulncheck: tools
	$(GOENV) $(GOVULNCHECK) ./...

tidy:
	go mod tidy

tidy-check: tidy
	git diff --exit-code -- go.mod go.sum

# What GitHub Actions runs on Linux, Windows, and macOS. Same commands locally: make ci
ci: fmt-check tidy-check vet lint vulncheck test build

TOOLS_STAMP = $(TOOLS)/.stamp-$(GOFUMPT_VERSION)-$(GOLANGCI_LINT_VERSION)-$(GOVULNCHECK_VERSION)-$(CYCLONEDX_GOMOD_VERSION)

tools: $(TOOLS_STAMP)

$(TOOLS_STAMP):
	mkdir -p $(TOOLS)
	GOBIN=$(TOOLS) go install mvdan.cc/gofumpt@$(GOFUMPT_VERSION)
	GOBIN=$(TOOLS) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	GOBIN=$(TOOLS) go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	GOBIN=$(TOOLS) go install github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@$(CYCLONEDX_GOMOD_VERSION)
	rm -f $(TOOLS)/.stamp-*
	touch $(TOOLS_STAMP)

hooks:
	git config core.hooksPath scripts/githooks
	@echo "Installed git hooks (core.hooksPath=scripts/githooks)."
	@echo "pre-commit: fmt-check tidy-check vet"
	@echo "pre-push: lint vulncheck"
	@echo "Skip with git commit --no-verify / git push --no-verify."

# The "-" signature is ad hoc: free and enough for this Mac, but not notarized.
app:
	rm -rf $(APP)
	mkdir -p $(APP)/Contents/MacOS $(APP)/Contents/Resources
	$(MAKE) build BIN=$(APP)/Contents/MacOS/bula
	cp internal/ui/bula.icns $(APP)/Contents/Resources/bula.icns
	sed -e 's/@VERSION@/$(VERSION)/' -e 's/@MACOS@/$(MACOSX_DEPLOYMENT_TARGET)/' packaging/macos/Info.plist > $(APP)/Contents/Info.plist
	plutil -lint $(APP)/Contents/Info.plist
	codesign --force --sign - $(APP)

dmg: app
	rm -rf dist/dmg $(DMG)
	mkdir -p dist/dmg
	cp -R $(APP) dist/dmg/
	ln -s /Applications dist/dmg/Applications
	if diskutil help image create from >/dev/null 2>&1; then \
		diskutil image create from --format UDZO --volumeName Bula dist/dmg $(DMG); \
	else \
		hdiutil create -volname Bula -srcfolder dist/dmg -format UDZO $(DMG); \
	fi
	rm -rf dist/dmg

darwin-dist: dmg
	mkdir -p dist
	cp $(APP)/Contents/MacOS/bula $(BINARY_DARWIN)

linux-dist:
	mkdir -p dist
	$(GOENV) go build -trimpath $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BINARY_LINUX) ./cmd/bula

windows-dist:
	mkdir -p dist
	$(GOENV) GOOS=windows GOARCH=amd64 go build -trimpath $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BINARY_WINDOWS) ./cmd/bula

# SHA-256 every release artifact present in dist/ (macOS DMG may be absent locally on Linux).
checksums:
	@mkdir -p dist
	@list=; \
	for f in $(RELEASE_BINS); do \
		if [ -f "dist/$$f" ]; then \
			list="$$list $$f"; \
		fi; \
	done; \
	if [ -z "$$list" ]; then \
		echo "checksums: no release files in dist/ (expected some of: $(RELEASE_BINS))"; \
		exit 1; \
	fi; \
	cd dist && shasum -a 256 $$list > SHA256SUMS

release-notes:
	scripts/release-notes.sh

# CycloneDX SBOM of the bula binary: every module it links, with licenses and the
# Go standard library. No serial number or timestamp, so the same commit always
# gives the same file.
sbom: tools
	mkdir -p dist
	$(GOENV) $(CYCLONEDX_GOMOD) app -json -licenses -std -noserial -notimestamp -main cmd/bula -output dist/bula.cdx.json .

# Build the Windows binary (pure Go, no CGO) from two separate checkouts of HEAD
# and fail unless the two are byte for byte identical.
reproducible-check:
	scripts/check-reproducible.sh

# Local macOS packaging: DMG, darwin binary, checksums, and notes for whatever is in dist/.
release: darwin-dist checksums release-notes

doctor: build
	$(BIN) doctor

ui: build
	$(BIN) ui
