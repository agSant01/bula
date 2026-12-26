GOFIPS140 ?= v1.26.0
GOFLAGS ?=
BIN ?= bin/bula
# Go's darwin/arm64 linker defaults to macOS 11.0. Wails CGO objects are
# built for a newer SDK, which produces ld warnings unless the versions match.
# Darwin-only CGO version flags. Linux/Windows jobs stay with the git/CI worker.
UNAME_S := $(shell uname -s)
ifeq ($(UNAME_S),Darwin)
MACOSX_DEPLOYMENT_TARGET ?= 13.0
CGO_VERSION_FLAGS = -mmacosx-version-min=$(MACOSX_DEPLOYMENT_TARGET)
LDFLAGS = -checklinkname=0 -extldflags=$(CGO_VERSION_FLAGS)
else
LDFLAGS = -checklinkname=0
endif

VERSION ?= 0.1.0
APP = dist/Bula.app
DMG = dist/Bula.dmg

.PHONY: build test ci tidy tidy-check doctor ui app dmg release

ifeq ($(UNAME_S),Darwin)
build:
	MACOSX_DEPLOYMENT_TARGET=$(MACOSX_DEPLOYMENT_TARGET) \
	CGO_CFLAGS="$(CGO_VERSION_FLAGS)" \
	CGO_LDFLAGS="$(CGO_VERSION_FLAGS)" \
	GOFIPS140=$(GOFIPS140) \
	go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BIN) ./cmd/bula

test:
	MACOSX_DEPLOYMENT_TARGET=$(MACOSX_DEPLOYMENT_TARGET) \
	CGO_CFLAGS="$(CGO_VERSION_FLAGS)" \
	CGO_LDFLAGS="$(CGO_VERSION_FLAGS)" \
	GOFIPS140=$(GOFIPS140) \
	go test -ldflags="$(LDFLAGS)" ./...
else
build:
	GOFIPS140=$(GOFIPS140) \
	go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BIN) ./cmd/bula

test:
	GOFIPS140=$(GOFIPS140) \
	go test -ldflags="$(LDFLAGS)" ./...
endif

ci: test build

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
	hdiutil create -volname Bula -srcfolder dist/dmg -format UDZO $(DMG)
	rm -rf dist/dmg

release: dmg

tidy:
	go mod tidy

tidy-check:
	go mod tidy
	git diff --exit-code -- go.mod go.sum

doctor: build
	$(BIN) doctor

ui: build
	$(BIN) ui
