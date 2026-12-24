.PHONY: build run clean test vet check migrate-up migrate-down

BINARY=bin/netbase-be

build:
	go build -trimpath -o $(BINARY) .

run: build
	./$(BINARY)

clean:
	rm -rf bin

test:
	go test -v -race -count=1 ./...

vet:
	go vet ./...

check:
	go mod verify
	go vet ./...
	go test -v -race -count=1 ./...

migrate-up:
	set -a && [ -f .env ] && . ./.env && set +a && migrate -path db/migrations -database "$$DATABASE_URL" up

migrate-down:
	set -a && [ -f .env ] && . ./.env && set +a && migrate -path db/migrations -database "$$DATABASE_URL" down 1
