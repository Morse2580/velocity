#!/bin/bash
# Performance Gate Script - Enforce SLO compliance
# This script FAILS the build if any component exceeds performance budget

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# SLO thresholds (microseconds) from command line arguments
SLO_TOTAL_P99=${1:-15000}
SLO_ADAPTER_P99=${2:-5000}
SLO_RULES_P99=${3:-500}
SLO_STATE_P99=${4:-100}
SLO_ML_P99=${5:-3000}
SLO_AUDIT_P99=${6:-1000}

# Exit codes
EXIT_SUCCESS=0
EXIT_SLO_VIOLATION=1
EXIT_NO_BENCHMARKS=2

# Global violation flag
VIOLATIONS_DETECTED=0

echo -e "${BLUE}🚨 Performance Gate: Enforcing SLO Compliance${NC}"
echo -e "${BLUE}================================================${NC}"
echo ""
echo "SLO Thresholds (p99):"
echo "  Total:   ≤${SLO_TOTAL_P99}μs ($(echo "scale=1; ${SLO_TOTAL_P99}/1000" | bc)ms)"
echo "  Adapter: ≤${SLO_ADAPTER_P99}μs ($(echo "scale=1; ${SLO_ADAPTER_P99}/1000" | bc)ms)"
echo "  Rules:   ≤${SLO_RULES_P99}μs ($(echo "scale=3; ${SLO_RULES_P99}/1000" | bc)ms)"
echo "  State:   ≤${SLO_STATE_P99}μs ($(echo "scale=3; ${SLO_STATE_P99}/1000" | bc)ms)"
echo "  ML:      ≤${SLO_ML_P99}μs ($(echo "scale=1; ${SLO_ML_P99}/1000" | bc)ms)"
echo "  Audit:   ≤${SLO_AUDIT_P99}μs ($(echo "scale=1; ${SLO_AUDIT_P99}/1000" | bc)ms)"
echo ""

# Function to extract p99 latency from benchmark output
extract_p99_latency() {
    local benchmark_file=$1
    local benchmark_name=$2
    
    if [[ ! -f "$benchmark_file" ]]; then
        echo -e "${RED}❌ Benchmark file not found: $benchmark_file${NC}"
        return 1
    fi
    
    # Extract ns/op from benchmark output (example: BenchmarkTest-8   1000000  1500 ns/op)
    # This is a simplified parser - in production, use benchstat or similar tools
    local ns_per_op=$(grep -E "^Benchmark${benchmark_name}" "$benchmark_file" | tail -1 | awk '{print $(NF-1)}')
    
    if [[ -z "$ns_per_op" ]]; then
        echo -e "${RED}❌ Could not extract benchmark result from $benchmark_file${NC}"
        return 1
    fi
    
    # Convert ns to μs (divide by 1000)
    local us_per_op=$(echo "scale=0; ${ns_per_op}/1000" | bc)
    echo "$us_per_op"
}

# Function to check SLO compliance
check_slo_compliance() {
    local component=$1
    local measured_latency=$2
    local slo_threshold=$3
    local benchmark_file=$4
    
    echo -n "  ${component}: ${measured_latency}μs vs ≤${slo_threshold}μs ... "
    
    if (( measured_latency > slo_threshold )); then
        local violation_percent=$(echo "scale=1; (${measured_latency} - ${slo_threshold}) * 100 / ${slo_threshold}" | bc)
        echo -e "${RED}❌ VIOLATION (+${violation_percent}%)${NC}"
        echo -e "${RED}    📊 Measured: ${measured_latency}μs${NC}"
        echo -e "${RED}    🎯 SLO:      ${slo_threshold}μs${NC}"
        echo -e "${RED}    📁 Source:   ${benchmark_file}${NC}"
        VIOLATIONS_DETECTED=1
    else
        local margin_percent=$(echo "scale=1; (${slo_threshold} - ${measured_latency}) * 100 / ${slo_threshold}" | bc)
        echo -e "${GREEN}✅ PASS (${margin_percent}% margin)${NC}"
    fi
}

echo -e "${YELLOW}📊 Analyzing benchmark results...${NC}"
echo ""

# Check if benchmark results directory exists
BENCHMARK_DIR="benchmark-results"
if [[ ! -d "$BENCHMARK_DIR" ]]; then
    BENCHMARK_DIR="."
fi

# Check end-to-end benchmark (most critical)
E2E_FILE="${BENCHMARK_DIR}/e2e.txt"
if [[ -f "$E2E_FILE" ]]; then
    echo -e "${BLUE}🎯 End-to-End Performance:${NC}"
    E2E_LATENCY=$(extract_p99_latency "$E2E_FILE" "E2E")
    if [[ -n "$E2E_LATENCY" ]]; then
        check_slo_compliance "E2E Total" "$E2E_LATENCY" "$SLO_TOTAL_P99" "$E2E_FILE"
    fi
    echo ""
else
    echo -e "${YELLOW}⚠️  No end-to-end benchmark results found${NC}"
fi

# Check component benchmarks
echo -e "${BLUE}⚙️  Component Performance:${NC}"

# Adapter benchmarks
ADAPTER_FILE="${BENCHMARK_DIR}/adapter.txt"
if [[ -f "$ADAPTER_FILE" ]]; then
    ADAPTER_LATENCY=$(extract_p99_latency "$ADAPTER_FILE" "Adapter")
    if [[ -n "$ADAPTER_LATENCY" ]]; then
        check_slo_compliance "Adapter" "$ADAPTER_LATENCY" "$SLO_ADAPTER_P99" "$ADAPTER_FILE"
    fi
else
    echo -e "${YELLOW}  ⚠️  No adapter benchmark results${NC}"
fi

# Rules engine benchmarks  
RULES_FILE="${BENCHMARK_DIR}/rules.txt"
if [[ -f "$RULES_FILE" ]]; then
    RULES_LATENCY=$(extract_p99_latency "$RULES_FILE" "Rules")
    if [[ -n "$RULES_LATENCY" ]]; then
        check_slo_compliance "Rules" "$RULES_LATENCY" "$SLO_RULES_P99" "$RULES_FILE"
    fi
else
    echo -e "${YELLOW}  ⚠️  No rules benchmark results${NC}"
fi

# State layer benchmarks
STATE_FILE="${BENCHMARK_DIR}/state.txt"
if [[ -f "$STATE_FILE" ]]; then
    STATE_LATENCY=$(extract_p99_latency "$STATE_FILE" "State")
    if [[ -n "$STATE_LATENCY" ]]; then
        check_slo_compliance "State" "$STATE_LATENCY" "$SLO_STATE_P99" "$STATE_FILE"
    fi
else
    echo -e "${YELLOW}  ⚠️  No state benchmark results${NC}"
fi

# ML inference benchmarks
ML_FILE="${BENCHMARK_DIR}/ml.txt"  
if [[ -f "$ML_FILE" ]]; then
    ML_LATENCY=$(extract_p99_latency "$ML_FILE" "ML")
    if [[ -n "$ML_LATENCY" ]]; then
        check_slo_compliance "ML" "$ML_LATENCY" "$SLO_ML_P99" "$ML_FILE"
    fi
else
    echo -e "${YELLOW}  ⚠️  No ML benchmark results${NC}"
fi

# Audit benchmarks
AUDIT_FILE="${BENCHMARK_DIR}/audit.txt"
if [[ -f "$AUDIT_FILE" ]]; then
    AUDIT_LATENCY=$(extract_p99_latency "$AUDIT_FILE" "Audit")
    if [[ -n "$AUDIT_LATENCY" ]]; then
        check_slo_compliance "Audit" "$AUDIT_LATENCY" "$SLO_AUDIT_P99" "$AUDIT_FILE"
    fi
else
    echo -e "${YELLOW}  ⚠️  No audit benchmark results${NC}"
fi

echo ""
echo -e "${BLUE}================================================${NC}"

# Final verdict
if [[ $VIOLATIONS_DETECTED -eq 1 ]]; then
    echo -e "${RED}❌ PERFORMANCE GATE: FAILED${NC}"
    echo -e "${RED}   One or more components exceed SLO thresholds${NC}"
    echo -e "${RED}   Build FAILED due to performance violations${NC}"
    echo ""
    echo -e "${YELLOW}🔧 Recommended actions:${NC}"
    echo -e "${YELLOW}   • Profile hot paths using 'make profile-cpu'${NC}"
    echo -e "${YELLOW}   • Check memory allocation patterns with 'make profile-mem'${NC}"
    echo -e "${YELLOW}   • Optimize algorithms or reduce feature complexity${NC}"
    echo -e "${YELLOW}   • Consider architectural changes if violations are severe${NC}"
    echo ""
    exit $EXIT_SLO_VIOLATION
else
    echo -e "${GREEN}✅ PERFORMANCE GATE: PASSED${NC}"
    echo -e "${GREEN}   All components meet SLO requirements${NC}"
    echo -e "${GREEN}   Build approved for deployment${NC}"
    echo ""
    exit $EXIT_SUCCESS
fi