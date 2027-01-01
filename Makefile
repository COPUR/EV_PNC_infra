.PHONY: dev-up dev-up-dry-run check test coverage

DRY_RUN ?= 0

dev-up:
	DEV_UP_DRY_RUN=$(DRY_RUN) EV_PNC_ENV=dev bash ./scripts/dev-up.sh

dev-up-dry-run:
	DEV_UP_DRY_RUN=1 EV_PNC_ENV=dev bash ./scripts/dev-up.sh

check:
	go vet ./...
	go run ./cmd/infra-check

test:
	go test -race -v ./...

coverage:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
