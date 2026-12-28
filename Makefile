.PHONY: up down test lint swag

up:
	docker compose up -d --build

down:
	docker compose down

test:
	go test ./...

lint:
	test -z "$$(gofmt -l .)"
	go vet ./...

swag:
	go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/api/main.go -o internal/apidocs --packageName apidocs --outputTypes go --parseInternal
