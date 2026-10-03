.PHONY: all build test lint certs run-server run-agent docker clean

all: build

build:
	go build -o bin/c2forge-server ./cmd/server
	go build -o bin/c2forge-agent ./cmd/agent

test:
	go test ./... -race -cover

lint:
	golangci-lint run

certs:
	mkdir -p certs
	openssl req -x509 -newkey rsa:4096 -keyout certs/server.key -out certs/server.crt -days 365 -nodes -subj "/CN=localhost"

run-server: build certs
	./bin/c2forge-server -config config.yaml

run-agent: build certs
	./bin/c2forge-agent -config agent.yaml

docker:
	docker-compose up --build

clean:
	rm -rf bin/ certs/
