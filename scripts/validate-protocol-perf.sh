#!/bin/bash
# Protocol Performance Validation Script
# Validates the >2ms improvement claim for protocol optimizations

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Performance requirements
MIN_IMPROVEMENT_US=2000  # 2ms in microseconds
MIN_IMPROVEMENT_PERCENT=50 # 50% improvement minimum
MAX_V2_FAST_PARSE_US=300   # 300μs max for V2 fast parsing
MAX_V2_STD_PARSE_US=500    # 500μs max for V2 standard parsing

# Exit codes
EXIT_SUCCESS=0
EXIT_PERFORMANCE_VIOLATION=1
EXIT_NO_BENCHMARKS=2
EXIT_INVALID_DATA=3

echo -e "${BLUE}🚀 Protocol Performance Validation${NC}"
echo -e "${BLUE}===================================${NC}"
echo ""
echo "Performance Requirements:"
echo "  • V2 improvement: ≥${MIN_IMPROVEMENT_US}μs (≥${MIN_IMPROVEMENT_PERCENT}% faster than V1)"
echo "  • V2 Fast parsing: ≤${MAX_V2_FAST_PARSE_US}μs"
echo "  • V2 Standard parsing: ≤${MAX_V2_STD_PARSE_US}μs"
echo ""

# Global tracking
TOTAL_VIOLATIONS=0
PROFILES_TESTED=0
declare -A PROFILE_RESULTS

# Function to run benchmarks and extract results
run_protocol_benchmarks() {
    local benchmark_file="benchmark-protocol-results.txt"
    
    echo -e "${CYAN}📊 Running protocol benchmarks...${NC}"
    
    # Run the protocol comparison benchmarks
    if ! go test -bench=BenchmarkProtocolComparison -benchmem -benchtime=10s -count=5 \
        ./internal/protocol/... > "$benchmark_file" 2>&1; then
        echo -e "${RED}❌ Failed to run protocol benchmarks${NC}"
        cat "$benchmark_file"
        return 1
    fi
    
    echo -e "${GREEN}✅ Benchmarks completed successfully${NC}"
    return 0
}

# Function to extract benchmark timing from output
extract_benchmark_timing() {
    local benchmark_file=$1
    local benchmark_name=$2
    
    # Extract ns/op from benchmark output
    # Format: BenchmarkProtocolComparison/V1_Traditional_Parse-8    1000000    2500 ns/op    240 B/op    5 allocs/op
    local ns_per_op=$(grep -E "^${benchmark_name}" "$benchmark_file" | \
        tail -1 | \
        awk '{for(i=1;i<=NF;i++) if($i ~ /ns\/op/) print $(i-1)}')
    
    if [[ -z "$ns_per_op" ]]; then
        echo -e "${RED}❌ Could not extract timing for $benchmark_name${NC}"
        return 1
    fi
    
    # Convert ns to μs
    local us_per_op=$(echo "scale=0; ${ns_per_op}/1000" | bc)
    echo "$us_per_op"
}

# Function to extract memory allocation from benchmark output
extract_benchmark_memory() {
    local benchmark_file=$1
    local benchmark_name=$2
    
    local bytes_per_op=$(grep -E "^${benchmark_name}" "$benchmark_file" | \
        tail -1 | \
        awk '{for(i=1;i<=NF;i++) if($i ~ /B\/op/) print $(i-1)}')
    
    if [[ -z "$bytes_per_op" ]]; then
        echo "0"
    else
        echo "$bytes_per_op"
    fi
}

# Function to validate protocol performance for a deployment profile
validate_protocol_performance() {
    local profile=$1
    local benchmark_file="benchmark-protocol-results.txt"
    
    echo -e "${YELLOW}🔍 Validating performance for profile: ${profile}${NC}"
    
    # Extract benchmark results
    local v1_parse_time=$(extract_benchmark_timing "$benchmark_file" "BenchmarkProtocolComparison/V1_Traditional_Parse")
    local v2_fast_parse_time=$(extract_benchmark_timing "$benchmark_file" "BenchmarkProtocolComparison/V2_Fast_Parse")
    local v2_std_parse_time=$(extract_benchmark_timing "$benchmark_file" "BenchmarkProtocolComparison/V2_Standard_Parse")
    
    if [[ -z "$v1_parse_time" || -z "$v2_fast_parse_time" || -z "$v2_std_parse_time" ]]; then
        echo -e "${RED}❌ Failed to extract benchmark data for $profile${NC}"
        return 1
    fi
    
    # Extract memory usage
    local v1_memory=$(extract_benchmark_memory "$benchmark_file" "BenchmarkProtocolComparison/V1_Traditional_Parse")
    local v2_fast_memory=$(extract_benchmark_memory "$benchmark_file" "BenchmarkProtocolComparison/V2_Fast_Parse")
    
    echo "  📈 V1 Traditional Parse: ${v1_parse_time}μs, ${v1_memory}B/op"
    echo "  📈 V2 Fast Parse: ${v2_fast_parse_time}μs, ${v2_fast_memory}B/op"  
    echo "  📈 V2 Standard Parse: ${v2_std_parse_time}μs"
    echo ""
    
    # Validate V2 Fast vs V1 improvement
    local improvement=$((v1_parse_time - v2_fast_parse_time))
    local improvement_percent=$(echo "scale=1; ($improvement * 100) / $v1_parse_time" | bc)
    
    echo "  🎯 Performance Analysis:"
    echo "    Improvement: ${improvement}μs (${improvement_percent}%)"
    
    local profile_violations=0
    
    # Check minimum improvement requirement (2ms = 2000μs)
    if (( improvement < MIN_IMPROVEMENT_US )); then
        echo -e "${RED}    ❌ VIOLATION: Improvement ${improvement}μs < required ${MIN_IMPROVEMENT_US}μs${NC}"
        ((profile_violations++))
        ((TOTAL_VIOLATIONS++))
    else
        echo -e "${GREEN}    ✅ PASS: Improvement meets ${MIN_IMPROVEMENT_US}μs requirement${NC}"
    fi
    
    # Check minimum improvement percentage
    local improvement_int=$(echo "$improvement_percent" | cut -d. -f1)
    if (( improvement_int < MIN_IMPROVEMENT_PERCENT )); then
        echo -e "${RED}    ❌ VIOLATION: Improvement ${improvement_percent}% < required ${MIN_IMPROVEMENT_PERCENT}%${NC}"
        ((profile_violations++))
        ((TOTAL_VIOLATIONS++))
    else
        echo -e "${GREEN}    ✅ PASS: Improvement meets ${MIN_IMPROVEMENT_PERCENT}% requirement${NC}"
    fi
    
    # Check V2 Fast parsing SLO
    if (( v2_fast_parse_time > MAX_V2_FAST_PARSE_US )); then
        echo -e "${RED}    ❌ VIOLATION: V2 Fast ${v2_fast_parse_time}μs > SLO ${MAX_V2_FAST_PARSE_US}μs${NC}"
        ((profile_violations++))
        ((TOTAL_VIOLATIONS++))
    else
        echo -e "${GREEN}    ✅ PASS: V2 Fast parsing meets ${MAX_V2_FAST_PARSE_US}μs SLO${NC}"
    fi
    
    # Check V2 Standard parsing SLO
    if (( v2_std_parse_time > MAX_V2_STD_PARSE_US )); then
        echo -e "${RED}    ❌ VIOLATION: V2 Standard ${v2_std_parse_time}μs > SLO ${MAX_V2_STD_PARSE_US}μs${NC}"
        ((profile_violations++))
        ((TOTAL_VIOLATIONS++))
    else
        echo -e "${GREEN}    ✅ PASS: V2 Standard parsing meets ${MAX_V2_STD_PARSE_US}μs SLO${NC}"
    fi
    
    # Memory usage improvement
    local memory_improvement=$((v1_memory - v2_fast_memory))
    local memory_improvement_percent=0
    if (( v1_memory > 0 )); then
        memory_improvement_percent=$(echo "scale=1; ($memory_improvement * 100) / $v1_memory" | bc)
    fi
    
    echo "    Memory improvement: ${memory_improvement}B (${memory_improvement_percent}%)"
    
    # Store results
    PROFILE_RESULTS["${profile}_violations"]=$profile_violations
    PROFILE_RESULTS["${profile}_improvement"]=$improvement
    PROFILE_RESULTS["${profile}_improvement_percent"]=$improvement_percent
    PROFILE_RESULTS["${profile}_v2_fast_time"]=$v2_fast_parse_time
    
    ((PROFILES_TESTED++))
    echo ""
    
    return $profile_violations
}

# Function to run Go test validation
run_go_test_validation() {
    echo -e "${CYAN}🧪 Running Go test validation...${NC}"
    
    if ! go test -v ./internal/protocol -run TestProtocolPerformanceValidation; then
        echo -e "${RED}❌ Go test validation failed${NC}"
        return 1
    fi
    
    echo -e "${GREEN}✅ Go test validation passed${NC}"
    return 0
}

# Function to generate performance report
generate_performance_report() {
    local report_file="protocol-performance-report-$(date +%Y%m%d-%H%M%S).txt"
    
    cat > "$report_file" << EOF
Protocol Performance Validation Report
Generated: $(date)

PERFORMANCE REQUIREMENTS:
- Minimum improvement: ${MIN_IMPROVEMENT_US}μs (${MIN_IMPROVEMENT_PERCENT}%)
- V2 Fast parsing SLO: ≤${MAX_V2_FAST_PARSE_US}μs  
- V2 Standard parsing SLO: ≤${MAX_V2_STD_PARSE_US}μs

VALIDATION RESULTS:
- Profiles tested: ${PROFILES_TESTED}
- Total violations: ${TOTAL_VIOLATIONS}

DEPLOYMENT PROFILE RESULTS:
EOF

    # Add profile-specific results
    for profile in onprem colo cloud_adjacent; do
        if [[ -n "${PROFILE_RESULTS["${profile}_improvement"]:-}" ]]; then
            cat >> "$report_file" << EOF

${profile}:
  - Violations: ${PROFILE_RESULTS["${profile}_violations"]}
  - Improvement: ${PROFILE_RESULTS["${profile}_improvement"]}μs (${PROFILE_RESULTS["${profile}_improvement_percent"]}%)
  - V2 Fast time: ${PROFILE_RESULTS["${profile}_v2_fast_time"]}μs
EOF
        fi
    done
    
    cat >> "$report_file" << EOF

OVERALL RESULT: $( (( TOTAL_VIOLATIONS == 0 )) && echo "PASS" || echo "FAIL" )

---
Generated by: $0
Command: $0 $@
EOF

    echo -e "${BLUE}📋 Performance report generated: $report_file${NC}"
}

# Function to check if bc calculator is available
check_dependencies() {
    if ! command -v bc &> /dev/null; then
        echo -e "${RED}❌ Error: 'bc' calculator not found. Please install bc.${NC}"
        echo "  Ubuntu/Debian: sudo apt-get install bc"
        echo "  macOS: brew install bc"
        exit 1
    fi
}

# Main execution
main() {
    echo -e "${BLUE}🔧 Checking dependencies...${NC}"
    check_dependencies
    
    echo -e "${BLUE}🏃 Running protocol benchmarks...${NC}"
    if ! run_protocol_benchmarks; then
        echo -e "${RED}❌ Failed to run benchmarks${NC}"
        exit $EXIT_NO_BENCHMARKS
    fi
    
    echo -e "${BLUE}📊 Validating performance across deployment profiles...${NC}"
    
    # Validate performance for each profile
    # Note: In a full implementation, we'd run separate benchmarks per profile
    # For now, we validate against the same benchmark data
    for profile in onprem colo cloud_adjacent; do
        if ! validate_protocol_performance "$profile"; then
            echo -e "${RED}⚠️  Profile $profile had violations${NC}"
        fi
    done
    
    echo -e "${BLUE}🧪 Running additional Go test validation...${NC}"
    if ! run_go_test_validation; then
        echo -e "${RED}⚠️  Go test validation had issues${NC}"
        ((TOTAL_VIOLATIONS++))
    fi
    
    echo -e "${BLUE}📋 Generating performance report...${NC}"
    generate_performance_report
    
    echo ""
    echo -e "${BLUE}===============================================${NC}"
    
    # Final verdict
    if (( TOTAL_VIOLATIONS == 0 )); then
        echo -e "${GREEN}🎉 PROTOCOL PERFORMANCE VALIDATION: PASSED${NC}"
        echo -e "${GREEN}   All protocol optimizations meet requirements${NC}"
        echo -e "${GREEN}   Ready for M1 integration${NC}"
        echo ""
        echo -e "${CYAN}Key achievements:${NC}"
        echo -e "${CYAN}  • >2ms parsing improvement validated${NC}"
        echo -e "${CYAN}  • >50% performance improvement confirmed${NC}" 
        echo -e "${CYAN}  • All SLO targets met${NC}"
        echo -e "${CYAN}  • Protocol optimization successful${NC}"
        
        exit $EXIT_SUCCESS
    else
        echo -e "${RED}❌ PROTOCOL PERFORMANCE VALIDATION: FAILED${NC}"
        echo -e "${RED}   ${TOTAL_VIOLATIONS} violation(s) detected across ${PROFILES_TESTED} profile(s)${NC}"
        echo -e "${RED}   Protocol optimizations do not meet requirements${NC}"
        echo ""
        echo -e "${YELLOW}🔧 Recommended actions:${NC}"
        echo -e "${YELLOW}   • Review protobuf message design for further optimization${NC}"
        echo -e "${YELLOW}   • Profile parsing code for bottlenecks${NC}"
        echo -e "${YELLOW}   • Consider more aggressive field type optimizations${NC}"
        echo -e "${YELLOW}   • Validate benchmark environment (CPU, memory)${NC}"
        echo -e "${YELLOW}   • Check for regression in parsing logic${NC}"
        
        exit $EXIT_PERFORMANCE_VIOLATION
    fi
}

# Handle script arguments
case "${1:-}" in
    --help|-h)
        echo "Usage: $0 [options]"
        echo ""
        echo "Options:"
        echo "  --help, -h     Show this help message"
        echo "  --quiet, -q    Suppress verbose output"
        echo ""
        echo "This script validates protocol performance improvements by:"
        echo "  1. Running protocol comparison benchmarks"
        echo "  2. Validating >2ms improvement requirement"
        echo "  3. Checking SLO compliance for V2 protocols"
        echo "  4. Generating performance reports"
        echo ""
        exit 0
        ;;
    --quiet|-q)
        exec > /dev/null 2>&1
        ;;
esac

# Run main function
main "$@"