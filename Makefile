.PHONY: build test lint vet clean

BINARY := mcp-server
CMD := ./cmd/server

build:
	go build -o $(BINARY) $(CMD)

test:
	go test -v -race ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

clean:
	rm -f $(BINARY)

all: vet test build
