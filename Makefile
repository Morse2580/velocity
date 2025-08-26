# Payment Decision Engine Makefile
# Implements Strategy A + C Elements testing approach with 3-tier validation

.PHONY: help build test clean docker deploy
.DEFAULT_GOAL := help

# Build configuration
GO_VERSION := 1.22
DOCKER_REGISTRY := ghcr.io
IMAGE_NAME := payment-engine
VERSION := $(shell git describe --tags --always --dirty)
BUILD_TIME := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
GIT_COMMIT := $(shell git rev-parse HEAD)

# SLO Configuration (microseconds)
SLO_TOTAL_P99 := 15000
SLO_ADAPTER_P99 := 5000
SLO_RULES_P99 := 500
SLO_STATE_P99 := 100
SLO_ML_P99 := 3000
SLO_AUDIT_P99 := 1000

# Test Configuration
TEST_TIMEOUT := 30m
RESULTS_DIR := ./test-results
DOCKER_COMPOSE_FILE := docker-compose.test.yml

# Colors for output
RED := \033[0;31m
GREEN := \033[0;32m
YELLOW := \033[1;33m
BLUE := \033[0;34m
NC := \033[0m # No Color

help: ## Show this help message
	@echo "Payment Decision Engine - Testing Strategy A + C Elements"
	@echo ""
	@echo "USAGE:"
	@echo "  make <target> [PROFILE=onprem|colo|cloud-adjacent] [TPS=1000] [DURATION=5m]"
	@echo ""
	@echo "FAST TRACK VALIDATION (<30s):"
	@printf "  $(GREEN)fast-track$(NC)          Run fast validation track (M1 protocol + smoke test)\n"
	@printf "  $(GREEN)fast-track-m1$(NC)       Run M1 protocol validation only\n"
	@printf "  $(GREEN)fast-track-smoke$(NC)    Run smoke test only\n"
	@echo ""
	@echo "3-TIER TESTING APPROACH:"
	@printf "  $(BLUE)tier1$(NC)               Run Tier 1: Protocol validation + unit tests\n"
	@printf "  $(BLUE)tier2$(NC)               Run Tier 2: Real infrastructure integration\n"
	@printf "  $(BLUE)tier3$(NC)               Run Tier 3: Production readiness validation\n"
	@printf "  $(YELLOW)test-all$(NC)             Run complete 3-tier testing suite\n"
	@echo ""
	@echo "SPECIALIZED TESTING:"
	@printf "  $(GREEN)load-test$(NC)           Run custom load test\n"
	@printf "  $(GREEN)slo-test$(NC)            Run SLO compliance testing\n"
	@printf "  $(GREEN)regression-test$(NC)     Run performance regression testing\n"
	@printf "  $(GREEN)chaos-test$(NC)          Run chaos engineering tests\n"
	@echo ""
	@echo "BUILD & DEPLOYMENT:"
	@printf "  $(BLUE)build$(NC)               Build all binaries\n"
	@printf "  $(BLUE)docker-build$(NC)        Build Docker images\n"
	@printf "  $(BLUE)docker-test$(NC)         Build and test with Docker infrastructure\n"
	@echo ""
	@echo "INFRASTRUCTURE:"
	@printf "  $(YELLOW)infra-up$(NC)             Start test infrastructure (docker-compose)\n"
	@printf "  $(YELLOW)infra-down$(NC)           Stop test infrastructure\n"
	@printf "  $(YELLOW)infra-logs$(NC)           View infrastructure logs\n"
	@echo ""
	@echo "REPORTING & ANALYSIS:"
	@printf "  $(GREEN)report$(NC)              Generate comprehensive test report\n"
	@printf "  $(GREEN)metrics$(NC)             Collect infrastructure metrics\n"
	@printf "  $(GREEN)coverage$(NC)            Generate coverage report\n"
	@echo ""
	@echo "VARIABLES:"
	@echo "  PROFILE=onprem|colo|cloud-adjacent  Deployment profile (default: onprem)"
	@echo "  TPS=1000                             Target transactions per second"
	@echo "  DURATION=5m                          Test duration"
	@echo "  SLO_ENFORCE=true                     Enable strict SLO enforcement"
	@echo ""

# Build targets

build: ## Build all binaries
	@echo "$(BLUE)[BUILD]$(NC) Building payment decision engine..."
	@go build -ldflags="-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitCommit=$(GIT_COMMIT)" -o bin/payment-engine ./cmd/engine
	@go build -ldflags="-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitCommit=$(GIT_COMMIT)" -o bin/adapter-iso8583 ./cmd/adapter-iso8583  
	@go build -ldflags="-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitCommit=$(GIT_COMMIT)" -o bin/adapter-http ./cmd/adapter-http
	@echo "$(GREEN)✅ Build completed$(NC)"

test: ## Run standard Go tests
	@echo "$(BLUE)[TEST]$(NC) Running standard Go tests..."
	@go test -race -timeout=$(TEST_TIMEOUT) ./...

clean: ## Clean build artifacts and test results
	@echo "$(YELLOW)[CLEAN]$(NC) Cleaning build artifacts..."
	@rm -rf bin/ $(RESULTS_DIR)/ coverage.out coverage.html
	@docker-compose -f $(DOCKER_COMPOSE_FILE) down -v 2>/dev/null || true
	@echo "$(GREEN)✅ Clean completed$(NC)"

# Fast Track Validation

fast-track: ## Run complete fast validation track (<30s)
	@echo "$(GREEN)[FAST-TRACK]$(NC) Running fast validation track..."
	@mkdir -p $(RESULTS_DIR)
	@./scripts/test-orchestrator.sh fast-track --profile=$(PROFILE) $(if $(SLO_ENFORCE),--slo-enforce)
	@echo "$(GREEN)✅ Fast track validation completed$(NC)"

fast-track-m1: ## Run M1 protocol validation only
	@echo "$(GREEN)[FAST-TRACK-M1]$(NC) Running M1 protocol validation..."
	@mkdir -p $(RESULTS_DIR)
	@go test -v -timeout=30s ./tests/fasttrack -run TestFastTrack_M1ProtocolValidation 2>&1 | tee $(RESULTS_DIR)/fast-track-m1.log
	@echo "$(GREEN)✅ M1 protocol validation completed$(NC)"

fast-track-smoke: ## Run smoke test only  
	@echo "$(GREEN)[FAST-TRACK-SMOKE]$(NC) Running smoke test..."
	@mkdir -p $(RESULTS_DIR)
	@go test -v -timeout=15s ./tests/fasttrack -run TestFastTrack_SmokeTest 2>&1 | tee $(RESULTS_DIR)/fast-track-smoke.log
	@echo "$(GREEN)✅ Smoke test completed$(NC)"

# 3-Tier Testing Strategy

tier1: ## Run Tier 1: Protocol validation + unit tests
	@echo "$(BLUE)[TIER-1]$(NC) Running Tier 1: Protocol validation + unit tests..."
	@mkdir -p $(RESULTS_DIR)
	@./scripts/test-orchestrator.sh tier1 --profile=$(PROFILE) $(if $(VERBOSE),--verbose) $(if $(SLO_ENFORCE),--slo-enforce)
	@echo "$(GREEN)✅ Tier 1 completed$(NC)"

tier2: infra-up ## Run Tier 2: Real infrastructure integration
	@echo "$(BLUE)[TIER-2]$(NC) Running Tier 2: Real infrastructure integration..."
	@mkdir -p $(RESULTS_DIR)
	@./scripts/test-orchestrator.sh tier2 --profile=$(PROFILE) $(if $(TPS),--tps=$(TPS)) $(if $(DURATION),--duration=$(DURATION)) $(if $(VERBOSE),--verbose)
	@echo "$(GREEN)✅ Tier 2 completed$(NC)"

tier3: infra-up ## Run Tier 3: Production readiness validation  
	@echo "$(BLUE)[TIER-3]$(NC) Running Tier 3: Production readiness validation..."
	@mkdir -p $(RESULTS_DIR)
	@./scripts/test-orchestrator.sh tier3 --profile=$(PROFILE) $(if $(SLO_ENFORCE),--slo-enforce) $(if $(VERBOSE),--verbose)
	@echo "$(GREEN)✅ Tier 3 completed$(NC)"

test-all: clean fast-track tier1 tier2 tier3 ## Run complete 3-tier testing suite
	@echo "$(YELLOW)[TEST-ALL]$(NC) Running complete testing suite..."
	@./scripts/test-orchestrator.sh all --profile=$(PROFILE) $(if $(SLO_ENFORCE),--slo-enforce) $(if $(VERBOSE),--verbose)
	@$(MAKE) report
	@echo "$(GREEN)🎯 Complete testing suite finished$(NC)"

# Specialized Testing

load-test: infra-up ## Run custom load test
	@echo "$(GREEN)[LOAD-TEST]$(NC) Running custom load test (TPS: $(TPS), Duration: $(DURATION))..."
	@mkdir -p $(RESULTS_DIR)
	@./scripts/test-orchestrator.sh load-test --profile=$(PROFILE) --tps=$(TPS) --duration=$(DURATION) $(if $(VERBOSE),--verbose)
	@echo "$(GREEN)✅ Load test completed$(NC)"

slo-test: infra-up ## Run SLO compliance testing
	@echo "$(GREEN)[SLO-TEST]$(NC) Running SLO compliance testing..."
	@mkdir -p $(RESULTS_DIR)
	@SLO_ENFORCE=true $(MAKE) tier3
	@echo "$(GREEN)✅ SLO compliance testing completed$(NC)"

regression-test: ## Run performance regression testing
	@echo "$(GREEN)[REGRESSION-TEST]$(NC) Running performance regression testing..."
	@mkdir -p $(RESULTS_DIR)
	@go test -v -timeout=60s ./tests/fasttrack -run TestFastTrack_PerformanceRegression 2>&1 | tee $(RESULTS_DIR)/regression-test.log
	@go test -v -timeout=300s ./tests/protocol -run TestProtocolRegressionDetection 2>&1 | tee -a $(RESULTS_DIR)/regression-test.log
	@echo "$(GREEN)✅ Performance regression testing completed$(NC)"

chaos-test: infra-up ## Run chaos engineering tests
	@echo "$(GREEN)[CHAOS-TEST]$(NC) Running chaos engineering tests..."
	@mkdir -p $(RESULTS_DIR)
	@go test -v -timeout=600s -tags=chaos ./tests/production -run TestPhase3_FailureRecovery 2>&1 | tee $(RESULTS_DIR)/chaos-test.log
	@echo "$(GREEN)✅ Chaos engineering tests completed$(NC)"

# Docker & Infrastructure

docker-build: ## Build Docker images
	@echo "$(BLUE)[DOCKER-BUILD]$(NC) Building Docker images..."
	@docker build -f deploy/docker/engine.Dockerfile -t $(DOCKER_REGISTRY)/$(IMAGE_NAME):$(VERSION) -t $(DOCKER_REGISTRY)/$(IMAGE_NAME):latest .
	@docker build -f deploy/docker/adapter-iso8583.Dockerfile -t $(DOCKER_REGISTRY)/$(IMAGE_NAME)-iso8583:$(VERSION) .
	@docker build -f deploy/docker/adapter-http.Dockerfile -t $(DOCKER_REGISTRY)/$(IMAGE_NAME)-http:$(VERSION) .
	@echo "$(GREEN)✅ Docker images built$(NC)"

docker-test: docker-build infra-up ## Build and test with Docker infrastructure
	@echo "$(BLUE)[DOCKER-TEST]$(NC) Running tests with Docker infrastructure..."
	@$(MAKE) tier2 tier3
	@echo "$(GREEN)✅ Docker testing completed$(NC)"

infra-up: ## Start test infrastructure (docker-compose)
	@echo "$(YELLOW)[INFRA-UP]$(NC) Starting test infrastructure..."
	@docker-compose -f $(DOCKER_COMPOSE_FILE) up -d --wait
	@echo "$(GREEN)✅ Infrastructure started$(NC)"

infra-down: ## Stop test infrastructure  
	@echo "$(YELLOW)[INFRA-DOWN]$(NC) Stopping test infrastructure..."
	@docker-compose -f $(DOCKER_COMPOSE_FILE) down -v
	@echo "$(GREEN)✅ Infrastructure stopped$(NC)"

infra-logs: ## View infrastructure logs
	@docker-compose -f $(DOCKER_COMPOSE_FILE) logs -f

infra-status: ## Check infrastructure status
	@echo "$(YELLOW)[INFRA-STATUS]$(NC) Infrastructure status:"
	@docker-compose -f $(DOCKER_COMPOSE_FILE) ps

# Reporting & Analysis

report: ## Generate comprehensive test report
	@echo "$(GREEN)[REPORT]$(NC) Generating comprehensive test report..."
	@mkdir -p $(RESULTS_DIR)
	@if [ -f "$(RESULTS_DIR)/tier3-production-readiness.log" ]; then \
		./scripts/generate-production-report.sh $(RESULTS_DIR) > $(RESULTS_DIR)/comprehensive-report.md; \
		echo "$(GREEN)📊 Comprehensive report: $(RESULTS_DIR)/comprehensive-report.md$(NC)"; \
	else \
		echo "$(YELLOW)⚠️  No Tier 3 results found. Run 'make tier3' first.$(NC)"; \
	fi

metrics: infra-up ## Collect infrastructure metrics
	@echo "$(GREEN)[METRICS]$(NC) Collecting infrastructure metrics..."
	@mkdir -p $(RESULTS_DIR)
	@./scripts/collect-metrics.sh > $(RESULTS_DIR)/current-metrics.json
	@echo "$(GREEN)📈 Metrics saved to $(RESULTS_DIR)/current-metrics.json$(NC)"

coverage: ## Generate coverage report
	@echo "$(GREEN)[COVERAGE]$(NC) Generating coverage report..."
	@go test -race -coverprofile=coverage.out -covermode=atomic ./...
	@go tool cover -html=coverage.out -o coverage.html
	@echo "$(GREEN)📊 Coverage report: coverage.html$(NC)"

# M1 Protocol Specific Targets

m1-validate: ## Run comprehensive M1 protocol validation
	@echo "$(GREEN)[M1-VALIDATE]$(NC) Running comprehensive M1 protocol validation..."
	@mkdir -p $(RESULTS_DIR)
	@./scripts/test-orchestrator.sh m1-validate --profile=$(PROFILE) $(if $(VERBOSE),--verbose)
	@echo "$(GREEN)⚡ M1 protocol validation completed$(NC)"

m1-benchmark: ## Run M1 protocol benchmarks
	@echo "$(GREEN)[M1-BENCHMARK]$(NC) Running M1 protocol benchmarks..."
	@mkdir -p $(RESULTS_DIR)
	@go test -bench=BenchmarkM1ProtocolComparison -benchmem -benchtime=30s -count=5 ./tests/protocol/... 2>&1 | tee $(RESULTS_DIR)/m1-benchmark.log
	@echo "$(GREEN)⚡ M1 benchmarks completed$(NC)"

# CI/CD Integration Targets

ci-fast-track: ## CI: Fast track validation (used by GitHub Actions)
	@echo "$(GREEN)[CI-FAST-TRACK]$(NC) CI Fast track validation..."
	@mkdir -p $(RESULTS_DIR)
	@timeout 60s $(MAKE) fast-track PROFILE=$(PROFILE)
	@echo "$(GREEN)✅ CI fast track completed$(NC)"

ci-full-pipeline: ## CI: Full pipeline (used by GitHub Actions)
	@echo "$(BLUE)[CI-FULL-PIPELINE]$(NC) CI Full pipeline..."
	@$(MAKE) clean
	@$(MAKE) build
	@$(MAKE) fast-track PROFILE=$(PROFILE)
	@$(MAKE) tier1 PROFILE=$(PROFILE)
	@$(MAKE) docker-build
	@$(MAKE) tier2 PROFILE=$(PROFILE) TPS=$(TPS) DURATION=$(DURATION)
	@$(MAKE) tier3 PROFILE=$(PROFILE) SLO_ENFORCE=true
	@$(MAKE) report
	@echo "$(GREEN)🎯 CI full pipeline completed$(NC)"

# Deployment Targets (placeholder for deployment scripts)

deploy-onprem: ## Deploy to on-premises environment
	@echo "$(BLUE)[DEPLOY-ONPREM]$(NC) Deploying to on-premises..."
	@echo "Implementation: kubectl apply -f deploy/k8s/onprem/"

deploy-colo: ## Deploy to colocation environment
	@echo "$(BLUE)[DEPLOY-COLO]$(NC) Deploying to colocation..."
	@echo "Implementation: kubectl apply -f deploy/k8s/colo/"

deploy-cloud: ## Deploy to cloud-adjacent environment
	@echo "$(BLUE)[DEPLOY-CLOUD]$(NC) Deploying to cloud-adjacent..."
	@echo "Implementation: kubectl apply -f deploy/k8s/cloud-adjacent/"

# Development helpers

dev-setup: ## Set up development environment
	@echo "$(BLUE)[DEV-SETUP]$(NC) Setting up development environment..."
	@go mod download
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@go install golang.org/x/tools/cmd/goimports@latest
	@echo "$(GREEN)✅ Development environment ready$(NC)"

lint: ## Run linting
	@echo "$(BLUE)[LINT]$(NC) Running linting..."
	@golangci-lint run --timeout=5m

fmt: ## Format code
	@echo "$(BLUE)[FMT]$(NC) Formatting code..."
	@goimports -w .
	@go mod tidy

# Performance testing profiles

perf-baseline: infra-up ## Run baseline performance test
	@$(MAKE) load-test TPS=1000 DURATION=5m PROFILE=$(PROFILE)

perf-stress: infra-up ## Run stress performance test  
	@$(MAKE) load-test TPS=5000 DURATION=3m PROFILE=$(PROFILE)

perf-endurance: infra-up ## Run endurance performance test
	@$(MAKE) load-test TPS=1500 DURATION=15m PROFILE=$(PROFILE)

# Debug and troubleshooting

debug-logs: ## View debug logs from test infrastructure
	@docker-compose -f $(DOCKER_COMPOSE_FILE) logs payment-engine | tail -100

debug-metrics: infra-up ## Debug metrics collection
	@curl -s http://localhost:9000/api/v1/query?query=up | jq .

debug-health: infra-up ## Check health of all services
	@echo "=== Service Health Check ==="
	@curl -f http://localhost:8080/health && echo "✅ Payment Engine"
	@curl -f http://localhost:8080/api/v1/health/postgres && echo "✅ PostgreSQL"
	@curl -f http://localhost:8080/api/v1/health/redis && echo "✅ Redis"
	@curl -f http://localhost:8080/api/v1/health/kafka && echo "✅ Kafka"
	@curl -f http://localhost:8080/api/v1/health/vault && echo "✅ Vault"

# Variables for testing
PROFILE ?= onprem
TPS ?= 1000
DURATION ?= 5m
VERBOSE ?= false
SLO_ENFORCE ?= false