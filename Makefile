.PHONY: build test docker-test vet demo clean

build: ## compile hub + demo app
	go build -o bin/hub ./cmd/hub
	go build -o bin/app ./examples/app

test: ## run the test suite
	go test ./...

docker-test: ## run tests (race + coverage) in a Linux container
	docker run --rm -v "$(CURDIR):/src" -w /src golang:1.26 go test -race -cover ./...

vet: ## static checks
	go vet ./...

demo: ## run the end-to-end logout cascade demo
	docker compose -f deploy/docker-compose.yml up --build --abort-on-container-exit --exit-code-from demo

clean:
	rm -rf bin
