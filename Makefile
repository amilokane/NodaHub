export CGO_ENABLED := 0
export GOTOOLCHAIN := local
EXE := $(if $(filter Windows_NT,$(OS)),.exe)

.PHONY: build web test lint clean
build: web
	go build -o bin/nodahub$(EXE) ./cmd/nodahub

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
