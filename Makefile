VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | tr -cd "a-zA-Z0-9._+-" | grep . || echo dev)
FLAGS = -trimpath -ldflags "-s -w -X navi/internal/cli.version=$(VERSION)"

.PHONY: build release windows-amd64 dist core-linux-amd64 test vet fmt integration clean

build:
	./hako go build -trimpath -o navi ./cmd/navi

core-linux-amd64:
	./scripts/fetch-core.sh linux amd64

release: core-linux-amd64
	./hako env GOOS=linux GOARCH=amd64 go build -tags bundled $(FLAGS) -o navi ./cmd/navi

windows-amd64:
	./scripts/fetch-core.sh windows amd64
	./hako env GOOS=windows GOARCH=amd64 go build -tags bundled $(FLAGS) -o navi.exe ./cmd/navi

dist: release windows-amd64
	mkdir -p dist
	cp navi dist/navi-linux-amd64
	cp navi.exe dist/navi-windows-amd64.exe
	cd dist && sha256sum navi-linux-amd64 navi-windows-amd64.exe > SHA256SUMS

test:
	./hako go test ./...

vet:
	./hako go vet ./...

fmt:
	./hako gofmt -l -w cmd internal

integration: release
	./tests/integration/compose.sh

clean:
	rm -f navi navi.exe dist/navi-linux-amd64 dist/navi-windows-amd64.exe dist/SHA256SUMS
