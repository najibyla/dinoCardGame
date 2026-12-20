.PHONY: build run client test lint check demo clean

build:
	go build -o bin/server ./cmd/server
	go build -o bin/client ./cmd/client

run: build
	./bin/server -addr :7777

client: build
	./bin/client

test:
	go test ./... -race

lint:
	gofmt -l . && go vet ./...

# Ce que la CI execute, et ce qu'il faut faire passer avant toute fusion.
check: lint test

# Regenere demo/demo.gif. Demande vhs et tmux.
demo: build
	vhs demo/demo.tape

clean:
	rm -rf bin/
