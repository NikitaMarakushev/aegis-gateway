.PHONY: run build test lint clean

run:
	go run cmd/gateway/main.go

build:
	CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o bin/gateway cmd/gateway/main.go

test:
	go test -v -race -cover ./...

lint:
	golangci-lint run

clean:
	rm -rf bin/
	go clean

deps:
	go mod download
	go mod tidy