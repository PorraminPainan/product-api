.PHONY: run test fmt vet

run:
	go run ./cmd/api

test:
	go test -race ./...

fmt:
	gofmt -w .

vet:
	go vet ./...
