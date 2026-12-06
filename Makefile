export CGO_ENABLED := 0
export GOTOOLCHAIN := local
EXE := $(if $(filter Windows_NT,$(OS)),.exe)
COMMIT ?= $(shell git rev-parse HEAD)
BUILD_TIME ?= $(shell node -p "new Date().toISOString()")
VERSION_PKG := github.com/nodahub/nodahub/internal/version
VERSION_FLAG := $(if $(VERSION),-X $(VERSION_PKG).Version=$(VERSION))

.PHONY: build web test lint clean
build: web
	go build -ldflags "$(VERSION_FLAG) -X $(VERSION_PKG).Commit=$(COMMIT) -X $(VERSION_PKG).BuildTime=$(BUILD_TIME)" -o bin/nodahub$(EXE) ./cmd/nodahub

web:
	pnpm --dir web install --frozen-lockfile
	pnpm --dir web build

test:
	go test -v ./...

lint:
	gofmt -l cmd internal
	go vet ./...

clean:
	node -e "for (const p of ['bin','web/dist']) require('fs').rmSync(p,{recursive:true,force:true})"
