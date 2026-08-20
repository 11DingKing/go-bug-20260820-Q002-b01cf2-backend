.PHONY: build test vet fmt tidy run-server run-scheduler run-executor migrate test-race

build:
	go build ./...

test:
	go test -timeout=300s -count=1 ./...

test-race:
	go test -race -timeout=420s -count=1 ./...

vet:
	go vet ./...

fmt:
	go fmt ./...

tidy:
	go mod tidy

run-server:
	go run ./cmd/server

run-scheduler:
	go run ./cmd/scheduler

run-executor:
	go run ./cmd/executor

migrate:
	go run ./cmd/migrate
