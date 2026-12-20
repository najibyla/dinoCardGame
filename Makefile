.PHONY: build run test lint check clean

build:
	go build -o bin/server ./cmd/server

run:
	go run ./cmd/server -addr :7777

test:
	go test ./... -race

lint:
	gofmt -l . && go vet ./...

# Ce que la CI execute, et ce qu'il faut faire passer avant toute fusion.
check: lint test

clean:
	rm -rf bin/
