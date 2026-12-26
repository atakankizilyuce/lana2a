VERSION := v$(shell cat VERSION)
EXE := $(shell go env GOEXE)

.PHONY: build check test race package
build:
	go build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/lana2a$(EXE) ./cmd/lana2a

check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go mod tidy -diff
	go mod verify
	go vet ./...

test:
	go test -count=1 ./...

race:
	go test -race -count=1 ./...

package:
	bash scripts/package.sh
