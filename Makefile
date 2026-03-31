.PHONY: build test test-coverage lint clean install snapshot security

build:
	go build -o kube-lens .

test:
	go test -race -count=1 ./...

test-coverage:
	go test -race -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

lint:
	golangci-lint run ./...

clean:
	rm -f kube-lens coverage.out

install:
	go install .

snapshot:
	goreleaser release --snapshot --clean

security:
	gosec ./...
	govulncheck ./...
