BINARY := bin/glab-operator

.PHONY: test lint build fmt

fmt:
	gofmt -w .

lint:
	go vet ./...

test:
	go test -race -count=1 ./...

build:
	CGO_ENABLED=0 go build -o $(BINARY) ./cmd/manager
