# DevMetrics Makefile

.PHONY: build test clean docker-build docker-up docker-down proto lint fmt deps help

# Variables
BINARY_DIR=bin
DOCKER_COMPOSE_FILE=docker-compose.yml
MAIN_AGGREGATOR=cmd/aggregator/main.go
MAIN_GITHUB_COLLECTOR=cmd/github-collector/main.go

# Build targets
build: build-aggregator build-github-collector ## Build all binaries

build-aggregator: ## Build aggregator binary
	@echo "Building aggregator..."
	@mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o $(BINARY_DIR)/aggregator $(MAIN_AGGREGATOR)

build-github-collector: ## Build GitHub collector binary
	@echo "Building GitHub collector..."
	@mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o $(BINARY_DIR)/github-collector $(MAIN_GITHUB_COLLECTOR)

# Development targets
run-aggregator: ## Run aggregator locally
	go run $(MAIN_AGGREGATOR)

run-github-collector: ## Run GitHub collector locally
	go run $(MAIN_GITHUB_COLLECTOR)

# Testing
test: ## Run all tests
	go test -v ./...

test-coverage: ## Run tests with coverage
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

test-race: ## Run tests with race detection
	go test -race -short ./...

# Code quality
lint: ## Run linter
	golangci-lint run

fmt: ## Format code
	go fmt ./...
	goimports -w .

vet: ## Run go vet
	go vet ./...

# Dependencies
deps: ## Download dependencies
	go mod download
	go mod tidy

deps-update: ## Update dependencies
	go get -u ./...
	go mod tidy

# Protocol Buffers
proto: ## Generate protobuf code
	protoc --go_out=. --go-grpc_out=. proto/*.proto

# Docker targets
docker-build: ## Build Docker images
	docker build -f Dockerfile.aggregator -t devmetrics/aggregator:latest .
	docker build -f Dockerfile.github-collector -t devmetrics/github-collector:latest .

docker-up: ## Start Docker services
	docker-compose -f $(DOCKER_COMPOSE_FILE) up -d

docker-down: ## Stop Docker services
	docker-compose -f $(DOCKER_COMPOSE_FILE) down

docker-logs: ## View Docker logs
	docker-compose -f $(DOCKER_COMPOSE_FILE) logs -f

docker-restart: docker-down docker-up ## Restart Docker services

# Database migrations (if using PostgreSQL)
migrate-up: ## Run database migrations
	migrate -path migrations -database $(DATABASE_URL) up

migrate-down: ## Rollback database migrations
	migrate -path migrations -database $(DATABASE_URL) down

# Load testing
load-test: ## Run load tests
	ghz --insecure \
		--proto proto/metrics.proto \
		--call devmetrics.MetricsService.RecordMetric \
		--data-file testdata/sample-metrics.json \
		--rps 100 \
		--duration 30s \
		localhost:50051

# Kubernetes
k8s-deploy: ## Deploy to Kubernetes
	kubectl apply -f kubernetes/

k8s-delete: ## Delete from Kubernetes
	kubectl delete -f kubernetes/

k8s-logs: ## View Kubernetes logs
	kubectl logs -f deployment/devmetrics-aggregator

# Cleanup
clean: ## Clean build artifacts
	rm -rf $(BINARY_DIR)
	rm -f coverage.out coverage.html
	docker system prune -f

# Utilities
logs: ## View application logs (when running locally)
	tail -f logs/*.log

health-check: ## Check service health
	curl -f http://localhost:8080/health || exit 1
	grpcurl -plaintext localhost:50051 devmetrics.MetricsService/Health

generate-sample-data: ## Generate sample metrics for testing
	go run scripts/generate-sample-data.go

# Help
help: ## Display this help message
	@echo "DevMetrics Makefile"
	@echo "==================="
	@echo ""
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

# Default target
.DEFAULT_GOAL := help