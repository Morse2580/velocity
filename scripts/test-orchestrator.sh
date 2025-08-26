#!/bin/bash
# Test Orchestrator for Payment Engine Testing Strategy A + C Elements
# Provides centralized testing control with 3-tier validation approach

set -euo pipefail

# Configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
RESULTS_DIR="$PROJECT_ROOT/test-results"
COMPOSE_FILE="$PROJECT_ROOT/docker-compose.test.yml"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Test tier configuration
TIER1_TIMEOUT="60s"
TIER2_TIMEOUT="10m"
TIER3_TIMEOUT="30m"

# SLO thresholds (microseconds)
SLO_TOTAL_P99=15000
SLO_ADAPTER_P99=5000
SLO_RULES_P99=500
SLO_STATE_P99=100
SLO_ML_P99=3000
SLO_AUDIT_P99=1000

log() {
    echo -e "${BLUE}[$(date +'%Y-%m-%d %H:%M:%S')]${NC} $1"
}

success() {
    echo -e "${GREEN}✅ $1${NC}"
}

warning() {
    echo -e "${YELLOW}⚠️  $1${NC}"
}

error() {
    echo -e "${RED}❌ $1${NC}"
}

# Create results directory
mkdir -p "$RESULTS_DIR"

# Usage information
usage() {
    cat << EOF
Payment Engine Test Orchestrator

USAGE:
    $0 <command> [options]

COMMANDS:
    fast-track      Run fast validation track (<30s)
    tier1           Run Tier 1: Protocol validation + unit tests
    tier2           Run Tier 2: Real infrastructure integration  
    tier3           Run Tier 3: Production readiness validation
    all             Run all testing tiers sequentially
    m1-validate     Run M1 protocol validation specifically
    load-test       Run custom load test with specified profile
    cleanup         Clean up test infrastructure
    
OPTIONS:
    --profile PROFILE   Deployment profile (onprem, colo, cloud-adjacent)
    --tps TPS          Target transactions per second for load tests
    --duration DURATION Test duration (e.g., 5m, 30s)
    --no-cleanup       Skip cleanup after tests
    --verbose          Enable verbose logging
    --slo-enforce      Enforce strict SLO compliance (fail on violations)

EXAMPLES:
    $0 fast-track                              # Quick validation
    $0 tier1 --profile onprem                  # Protocol validation for on-prem
    $0 tier2 --tps 1000 --duration 5m         # Integration test at 1000 TPS
    $0 tier3 --slo-enforce                     # Production readiness with strict SLOs  
    $0 load-test --profile colo --tps 2000 --duration 3m
    $0 all --profile onprem --verbose         # Full testing suite

EOF
}

# Parse command line arguments
COMMAND=""
PROFILE="onprem"
TPS="1000"
DURATION="2m"
CLEANUP=true
VERBOSE=false
SLO_ENFORCE=false

while [[ $# -gt 0 ]]; do
    case $1 in
        fast-track|tier1|tier2|tier3|all|m1-validate|load-test|cleanup)
            COMMAND="$1"
            shift
            ;;
        --profile)
            PROFILE="$2"
            shift 2
            ;;
        --tps)
            TPS="$2"
            shift 2
            ;;
        --duration)
            DURATION="$2"
            shift 2
            ;;
        --no-cleanup)
            CLEANUP=false
            shift
            ;;
        --verbose)
            VERBOSE=true
            shift
            ;;
        --slo-enforce)
            SLO_ENFORCE=true
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            error "Unknown option: $1"
            usage
            exit 1
            ;;
    esac
done

if [[ -z "$COMMAND" ]]; then
    error "No command specified"
    usage
    exit 1
fi

# Validate profile
case "$PROFILE" in
    onprem|colo|cloud-adjacent)
        ;;
    *)
        error "Invalid profile: $PROFILE. Must be onprem, colo, or cloud-adjacent"
        exit 1
        ;;
esac

# Set verbose mode
if [[ "$VERBOSE" == "true" ]]; then
    set -x
fi

# Test execution functions

run_fast_track() {
    log "🚀 Starting Fast Track Validation (<30s)..."
    
    local start_time=$(date +%s)
    local fast_track_passed=true
    
    # M1 Protocol validation
    log "⚡ Running M1 Protocol Claims Validation..."
    if ! timeout "$TIER1_TIMEOUT" go test -v ./tests/fasttrack -run TestFastTrack_M1ProtocolValidation 2>&1 | tee "$RESULTS_DIR/fast-track-m1.log"; then
        error "M1 Protocol validation failed"
        fast_track_passed=false
    fi
    
    # Smoke test
    log "💨 Running Fast Track Smoke Test..."
    if ! timeout "$TIER1_TIMEOUT" go test -v ./tests/fasttrack -run TestFastTrack_SmokeTest 2>&1 | tee "$RESULTS_DIR/fast-track-smoke.log"; then
        error "Fast track smoke test failed"
        fast_track_passed=false
    fi
    
    # Performance regression check
    log "📊 Running Fast Track Regression Check..."
    if ! timeout "$TIER1_TIMEOUT" go test -v ./tests/fasttrack -run TestFastTrack_PerformanceRegression 2>&1 | tee "$RESULTS_DIR/fast-track-regression.log"; then
        warning "Performance regression detected"
        # Don't fail fast track on regression warnings
    fi
    
    local end_time=$(date +%s)
    local duration=$((end_time - start_time))
    
    echo "{\"fast_track_passed\": $fast_track_passed, \"duration_seconds\": $duration}" > "$RESULTS_DIR/fast-track-results.json"
    
    if [[ "$fast_track_passed" == "true" ]]; then
        success "Fast Track Validation completed in ${duration}s"
        return 0
    else
        error "Fast Track Validation failed in ${duration}s"
        return 1
    fi
}

run_tier1() {
    log "📋 Starting Tier 1: Protocol Validation + Unit Tests..."
    
    local tier1_passed=true
    
    # Unit tests with coverage
    log "🧪 Running unit tests with coverage..."
    if ! go test -race -coverprofile="$RESULTS_DIR/coverage.out" -covermode=atomic ./... 2>&1 | tee "$RESULTS_DIR/tier1-unit-tests.log"; then
        error "Unit tests failed"
        tier1_passed=false
    fi
    
    # Generate coverage report
    go tool cover -html="$RESULTS_DIR/coverage.out" -o "$RESULTS_DIR/coverage.html"
    
    # M1 Protocol validation (comprehensive)
    log "⚡ Running comprehensive M1 Protocol validation..."
    if ! timeout "$TIER1_TIMEOUT" go test -v ./tests/protocol -run TestM1ProtocolClaims_ImmediateValidation 2>&1 | tee "$RESULTS_DIR/tier1-m1-protocol.log"; then
        error "M1 Protocol comprehensive validation failed"
        tier1_passed=false
    fi
    
    # Protocol SLO compliance
    log "📏 Running Protocol SLO compliance tests..."
    if ! timeout "$TIER1_TIMEOUT" go test -v ./tests/protocol -run TestProtocolSLOCompliance 2>&1 | tee "$RESULTS_DIR/tier1-protocol-slo.log"; then
        error "Protocol SLO compliance failed"
        tier1_passed=false
    fi
    
    # Benchmark comparison
    log "⚡ Running protocol benchmarks..."
    go test -bench=BenchmarkM1ProtocolComparison -benchmem -benchtime=10s -count=3 ./tests/protocol/... 2>&1 | tee "$RESULTS_DIR/tier1-benchmarks.log"
    
    if [[ "$tier1_passed" == "true" ]]; then
        success "Tier 1: Protocol Validation completed successfully"
        return 0
    else
        error "Tier 1: Protocol Validation failed"
        return 1
    fi
}

run_tier2() {
    log "🏗️  Starting Tier 2: Real Infrastructure Integration..."
    
    local tier2_passed=true
    
    # Start real infrastructure
    log "🚀 Starting real infrastructure services..."
    if ! docker-compose -f "$COMPOSE_FILE" up -d --wait; then
        error "Failed to start infrastructure services"
        return 1
    fi
    
    # Wait for services to be ready
    log "⏳ Waiting for services to be ready..."
    if ! timeout 120 "$SCRIPT_DIR/wait-for-services.sh"; then
        error "Services not ready within timeout"
        tier2_passed=false
    fi
    
    if [[ "$tier2_passed" == "true" ]]; then
        # Real infrastructure integration tests
        log "🔗 Running real infrastructure integration tests..."
        if ! timeout "$TIER2_TIMEOUT" go test -v -tags=integration ./tests/integration -run TestPhase2_RealInfrastructureIntegration 2>&1 | tee "$RESULTS_DIR/tier2-integration.log"; then
            error "Real infrastructure integration tests failed"
            tier2_passed=false
        fi
        
        # Protocol performance with real infrastructure
        log "⚡ Running protocol performance validation with real infrastructure..."
        if ! timeout "$TIER2_TIMEOUT" go test -v -tags=integration ./tests/integration -run TestPhase2_ProtocolPerformanceValidation 2>&1 | tee "$RESULTS_DIR/tier2-protocol-perf.log"; then
            error "Protocol performance validation with real infrastructure failed"
            tier2_passed=false
        fi
        
        # State consistency tests
        log "💾 Running state consistency tests..."
        if ! timeout "$TIER2_TIMEOUT" go test -v -tags=integration ./tests/integration -run TestPhase2_StateConsistency 2>&1 | tee "$RESULTS_DIR/tier2-state.log"; then
            error "State consistency tests failed"
            tier2_passed=false
        fi
        
        # Audit integrity tests
        log "📝 Running audit integrity tests..."
        if ! timeout "$TIER2_TIMEOUT" go test -v -tags=integration ./tests/integration -run TestPhase2_AuditIntegrity 2>&1 | tee "$RESULTS_DIR/tier2-audit.log"; then
            error "Audit integrity tests failed"
            tier2_passed=false
        fi
    fi
    
    # Collect infrastructure metrics
    log "📊 Collecting infrastructure metrics..."
    "$SCRIPT_DIR/collect-metrics.sh" > "$RESULTS_DIR/tier2-metrics.json" || warning "Failed to collect metrics"
    
    if [[ "$CLEANUP" == "true" ]]; then
        log "🧹 Cleaning up infrastructure services..."
        docker-compose -f "$COMPOSE_FILE" down -v
    fi
    
    if [[ "$tier2_passed" == "true" ]]; then
        success "Tier 2: Real Infrastructure Integration completed successfully"
        return 0
    else
        error "Tier 2: Real Infrastructure Integration failed"
        return 1
    fi
}

run_tier3() {
    log "🏭 Starting Tier 3: Production Readiness Validation..."
    
    local tier3_passed=true
    
    # Ensure infrastructure is running
    if ! docker-compose -f "$COMPOSE_FILE" ps | grep -q "Up"; then
        log "🚀 Starting infrastructure for Tier 3..."
        if ! docker-compose -f "$COMPOSE_FILE" up -d --wait; then
            error "Failed to start infrastructure for Tier 3"
            return 1
        fi
    fi
    
    # Production readiness validation
    log "🎯 Running production readiness validation..."
    if ! timeout "$TIER3_TIMEOUT" go test -v -tags=production ./tests/production -run TestPhase3_ProductionReadinessValidation 2>&1 | tee "$RESULTS_DIR/tier3-production-readiness.log"; then
        error "Production readiness validation failed"
        tier3_passed=false
    fi
    
    # Error budget consumption tests
    log "💰 Running error budget consumption tests..."
    if ! timeout "$TIER3_TIMEOUT" go test -v -tags=production ./tests/production -run TestPhase3_ErrorBudgetConsumption 2>&1 | tee "$RESULTS_DIR/tier3-error-budget.log"; then
        warning "Error budget consumption tests failed"
        # Don't fail Tier 3 on error budget warnings
    fi
    
    # Failure recovery tests
    log "🔄 Running failure recovery tests..."
    if ! timeout "$TIER3_TIMEOUT" go test -v -tags=production ./tests/production -run TestPhase3_FailureRecovery 2>&1 | tee "$RESULTS_DIR/tier3-failure-recovery.log"; then
        warning "Failure recovery tests failed"
        # Don't fail Tier 3 on recovery test warnings
    fi
    
    # High concurrency tests
    log "⚡ Running high concurrency tests..."
    if ! timeout "$TIER3_TIMEOUT" go test -v -tags=production ./tests/production -run TestPhase3_ConcurrencyAndRaceConditions 2>&1 | tee "$RESULTS_DIR/tier3-concurrency.log"; then
        error "High concurrency tests failed"
        tier3_passed=false
    fi
    
    # SLO enforcement validation
    if [[ "$SLO_ENFORCE" == "true" ]]; then
        log "🚨 Running strict SLO enforcement validation..."
        if ! "$SCRIPT_DIR/slo-enforcement.sh" "$RESULTS_DIR/tier3-production-readiness.log"; then
            error "Strict SLO enforcement failed"
            tier3_passed=false
        fi
    fi
    
    # Generate production readiness report
    log "📊 Generating production readiness report..."
    "$SCRIPT_DIR/generate-production-report.sh" "$RESULTS_DIR" > "$RESULTS_DIR/production-readiness-report.md"
    
    if [[ "$CLEANUP" == "true" ]]; then
        log "🧹 Cleaning up infrastructure services..."
        docker-compose -f "$COMPOSE_FILE" down -v
    fi
    
    if [[ "$tier3_passed" == "true" ]]; then
        success "Tier 3: Production Readiness Validation completed successfully"
        cat "$RESULTS_DIR/production-readiness-report.md"
        return 0
    else
        error "Tier 3: Production Readiness Validation failed"
        return 1
    fi
}

run_m1_validate() {
    log "⚡ Running focused M1 Protocol Validation..."
    
    # Fast track M1 validation
    if ! run_fast_track; then
        error "Fast track M1 validation failed"
        return 1
    fi
    
    # Comprehensive M1 validation
    log "🔬 Running comprehensive M1 validation..."
    if ! timeout "$TIER1_TIMEOUT" go test -v ./tests/protocol 2>&1 | tee "$RESULTS_DIR/m1-comprehensive.log"; then
        error "Comprehensive M1 validation failed"
        return 1
    fi
    
    # Generate M1 performance report
    "$SCRIPT_DIR/generate-m1-report.sh" "$RESULTS_DIR" > "$RESULTS_DIR/m1-performance-report.md"
    
    success "M1 Protocol Validation completed successfully"
    cat "$RESULTS_DIR/m1-performance-report.md"
}

run_load_test() {
    log "📈 Running custom load test (TPS: $TPS, Duration: $DURATION, Profile: $PROFILE)..."
    
    # Start infrastructure if needed
    if ! docker-compose -f "$COMPOSE_FILE" ps | grep -q "Up"; then
        log "🚀 Starting infrastructure for load test..."
        docker-compose -f "$COMPOSE_FILE" up -d --wait
    fi
    
    # Run custom load test
    log "⚡ Executing load test..."
    go test -v ./tests/integration -run TestCustomLoadTest \
        -args \
        -profile="$PROFILE" \
        -tps="$TPS" \
        -duration="$DURATION" \
        2>&1 | tee "$RESULTS_DIR/custom-load-test.log"
    
    if [[ "$CLEANUP" == "true" ]]; then
        docker-compose -f "$COMPOSE_FILE" down -v
    fi
    
    success "Custom load test completed"
}

cleanup_infrastructure() {
    log "🧹 Cleaning up test infrastructure..."
    
    # Stop and remove containers
    docker-compose -f "$COMPOSE_FILE" down -v || true
    
    # Clean up test data
    docker volume prune -f || true
    docker network prune -f || true
    
    success "Cleanup completed"
}

# Main execution
case "$COMMAND" in
    fast-track)
        run_fast_track
        ;;
    tier1)
        run_tier1
        ;;
    tier2)
        run_tier2
        ;;
    tier3)
        run_tier3
        ;;
    all)
        log "🎯 Running complete testing suite..."
        run_fast_track && run_tier1 && run_tier2 && run_tier3
        ;;
    m1-validate)
        run_m1_validate
        ;;
    load-test)
        run_load_test
        ;;
    cleanup)
        cleanup_infrastructure
        ;;
    *)
        error "Unknown command: $COMMAND"
        exit 1
        ;;
esac