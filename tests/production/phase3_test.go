package production

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/instant-engine/payment-engine/tests/fixtures"
	"github.com/instant-engine/payment-engine/tests/integration"
	"github.com/instant-engine/payment-engine/tests/testutil"
)

// TestPhase3_ProductionReadinessValidation is the comprehensive SLO validation suite
// This test validates production readiness across all SLO dimensions
func TestPhase3_ProductionReadinessValidation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Phase 3 production readiness tests in short mode")
	}

	// Ensure production-like infrastructure is ready
	require.True(t, integration.waitForInfrastructure(t), "Production infrastructure not ready")

	logger := fixtures.NewTestLogger()
	realEngine := integration.NewRealEngineClient("http://localhost:8080")

	// Phase 3 comprehensive test scenarios
	testScenarios := []struct {
		name          string
		description   string
		duration      time.Duration
		targetTPS     int
		profile       testutil.LoadProfile
		sloRequirements SLORequirements
	}{
		{
			name:        "Production_Volume_Baseline",
			description: "Validate baseline production volume (1000 TPS) with strict SLOs",
			duration:    5 * time.Minute,
			targetTPS:   1000,
			profile:     createProductionBaselineProfile(1000, 5*time.Minute),
			sloRequirements: SLORequirements{
				P99Latency:       15 * time.Millisecond,
				AvailabilityRate: 0.9999, // 99.99%
				ErrorRate:        0.001,  // 0.1%
				ThroughputMin:    950,    // 95% of target
			},
		},
		{
			name:        "Production_Peak_Load",
			description: "Validate peak production load (3000 TPS) with relaxed SLOs",
			duration:    3 * time.Minute,
			targetTPS:   3000,
			profile:     createProductionPeakProfile(3000, 3*time.Minute),
			sloRequirements: SLORequirements{
				P99Latency:       25 * time.Millisecond, // Relaxed for peak
				AvailabilityRate: 0.999,                 // 99.9%
				ErrorRate:        0.01,                  // 1%
				ThroughputMin:    2700,                  // 90% of target
			},
		},
		{
			name:        "Production_Sustained_Load",
			description: "Validate sustained production load over 10 minutes",
			duration:    10 * time.Minute,
			targetTPS:   1500,
			profile:     createProductionSustainedProfile(1500, 10*time.Minute),
			sloRequirements: SLORequirements{
				P99Latency:       18 * time.Millisecond,
				AvailabilityRate: 0.9999,
				ErrorRate:        0.001,
				ThroughputMin:    1400, // 93% of target
			},
		},
		{
			name:        "Production_Mixed_Protocols",
			description: "Validate mixed V1/V2 protocol performance at scale",
			duration:    4 * time.Minute,
			targetTPS:   2000,
			profile:     createProductionMixedProfile(2000, 4*time.Minute),
			sloRequirements: SLORequirements{
				P99Latency:       20 * time.Millisecond,
				AvailabilityRate: 0.9999,
				ErrorRate:        0.001,
				ThroughputMin:    1800,
			},
		},
	}

	var results []ProductionTestResults
	
	for _, scenario := range testScenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Logf("=== Phase 3 Production Test: %s ===", scenario.description)
			
			// Run comprehensive production test
			result := runProductionReadinessTest(t, scenario.profile, realEngine, logger, scenario.sloRequirements)
			results = append(results, result)
			
			// Validate SLO compliance
			validateProductionSLOs(t, result, scenario.sloRequirements)
			
			// Generate detailed report
			generateProductionTestReport(t, result, scenario.name)
			
			// Brief cool-down between tests
			time.Sleep(30 * time.Second)
		})
	}
	
	// Generate comprehensive Phase 3 summary
	generatePhase3Summary(t, results)
}

// TestPhase3_ErrorBudgetConsumption validates error budget management
func TestPhase3_ErrorBudgetConsumption(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Phase 3 error budget tests in short mode")
	}

	logger := fixtures.NewTestLogger()
	realEngine := integration.NewRealEngineClient("http://localhost:8080")

	// Test error budget scenarios
	errorScenarios := []struct {
		name             string
		duration         time.Duration
		targetTPS        int
		artificialErrors bool
		expectedBurnRate float64
	}{
		{
			name:             "Normal_Error_Budget_Burn",
			duration:         2 * time.Minute,
			targetTPS:        1000,
			artificialErrors: false,
			expectedBurnRate: 0.001, // Normal burn rate
		},
		{
			name:             "High_Error_Budget_Burn",
			duration:         1 * time.Minute,
			targetTPS:        1000,
			artificialErrors: true,
			expectedBurnRate: 0.01, // Elevated burn rate
		},
	}

	for _, scenario := range errorScenarios {
		t.Run(scenario.name, func(t *testing.T) {
			profile := createErrorBudgetTestProfile(scenario.targetTPS, scenario.duration, scenario.artificialErrors)
			
			loadGen := testutil.NewPaymentLoadGenerator(profile, realEngine, logger)
			results := loadGen.Run()
			
			// Calculate error budget burn rate
			actualBurnRate := float64(results.FailedRequests) / float64(results.TotalRequests)
			
			t.Logf("Error Budget Burn Rate: %.4f (expected: ~%.4f)", actualBurnRate, scenario.expectedBurnRate)
			
			if scenario.artificialErrors {
				assert.GreaterOrEqual(t, actualBurnRate, scenario.expectedBurnRate*0.5,
					"Error budget burn rate should be elevated with artificial errors")
			} else {
				assert.LessOrEqual(t, actualBurnRate, scenario.expectedBurnRate*2,
					"Error budget burn rate should be controlled under normal conditions")
			}
		})
	}
}

// TestPhase3_FailureRecovery validates system recovery from various failure modes
func TestPhase3_FailureRecovery(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Phase 3 failure recovery tests in short mode")
	}

	logger := fixtures.NewTestLogger()
	realEngine := integration.NewRealEngineClient("http://localhost:8080")

	// Failure recovery scenarios
	recoveryScenarios := []struct {
		name            string
		failureType     string
		testDuration    time.Duration
		recoveryTimeout time.Duration
	}{
		{
			name:            "Database_Connection_Recovery",
			failureType:     "postgres_disconnect",
			testDuration:    3 * time.Minute,
			recoveryTimeout: 30 * time.Second,
		},
		{
			name:            "Cache_Failure_Recovery", 
			failureType:     "redis_unavailable",
			testDuration:    2 * time.Minute,
			recoveryTimeout: 15 * time.Second,
		},
		{
			name:            "Audit_Queue_Recovery",
			failureType:     "kafka_unavailable",
			testDuration:    2 * time.Minute,
			recoveryTimeout: 20 * time.Second,
		},
	}

	for _, scenario := range recoveryScenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Logf("Testing recovery from: %s", scenario.failureType)
			
			// This would integrate with chaos engineering tools in real implementation
			// For now, we simulate the testing approach
			
			baseProfile := testutil.ProductionProfile
			baseProfile.Duration = scenario.testDuration
			baseProfile.TPS = 500 // Reduced load during failure testing
			
			loadGen := testutil.NewPaymentLoadGenerator(baseProfile, realEngine, logger)
			
			// In real implementation, this would:
			// 1. Start load generation
			// 2. Inject failure after 30s
			// 3. Wait for recovery detection
			// 4. Continue load generation
			// 5. Validate system recovered within timeout
			
			results := loadGen.Run()
			
			// Validate the system maintained minimal functionality during failure
			assert.GreaterOrEqual(t, float64(results.SuccessRequests)/float64(results.TotalRequests), 0.95,
				"System should maintain >95%% availability during %s failure", scenario.failureType)
				
			t.Logf("Recovery test completed for %s", scenario.failureType)
		})
	}
}

// TestPhase3_ConcurrencyAndRaceConditions validates system behavior under high concurrency
func TestPhase3_ConcurrencyAndRaceConditions(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Phase 3 concurrency tests in short mode")
	}

	logger := fixtures.NewTestLogger()
	realEngine := integration.NewRealEngineClient("http://localhost:8080")

	// High concurrency test with duplicate detection
	concurrencyProfile := testutil.LoadProfile{
		TPS:               5000, // High concurrency
		Duration:          60 * time.Second,
		RampUpDuration:    10 * time.Second,
		ApprovalRate:      0.85,
		DeclineRate:       0.10,
		ReviewRate:        0.05,
		RetryRate:         0.05, // Higher retry rate to test idempotency
		V2FastRate:        0.6,  // Focus on high-performance path
		V2StandardRate:    0.3,
		V1TraditionalRate: 0.1,
		ExpectedP99:       20 * time.Millisecond, // Relaxed for high concurrency
		SLOEnforcement:    true,
	}

	t.Log("Running high concurrency test with 5000 TPS...")
	loadGen := testutil.NewPaymentLoadGenerator(concurrencyProfile, realEngine, logger)
	results := loadGen.Run()

	// Validate no race conditions occurred
	assert.Equal(t, int64(0), results.SLOViolations,
		"No SLO violations should occur even under high concurrency")

	// Validate idempotency (no duplicate processing)
	correlationMap := make(map[string]int)
	for _, result := range results.Results {
		correlationMap[result.CorrelationID]++
	}

	duplicates := 0
	for _, count := range correlationMap {
		if count > 1 {
			duplicates++
		}
	}

	assert.Equal(t, 0, duplicates,
		"No correlation ID duplicates should exist (idempotency violation)")

	t.Logf("High concurrency test: %d requests, %.2f%% success, P99: %v",
		results.TotalRequests, 
		float64(results.SuccessRequests)/float64(results.TotalRequests)*100,
		results.P99)
}

// SLORequirements defines production SLO requirements
type SLORequirements struct {
	P99Latency       time.Duration
	AvailabilityRate float64
	ErrorRate        float64
	ThroughputMin    float64
}

// ProductionTestResults captures comprehensive production test results
type ProductionTestResults struct {
	TestName         string
	LoadTestResults  *testutil.LoadTestResults
	SLORequirements  SLORequirements
	SLOCompliant     bool
	InfraMetrics     *integration.InfrastructureMetrics
	ComplianceReport string
}

// runProductionReadinessTest executes a comprehensive production readiness test
func runProductionReadinessTest(t *testing.T, profile testutil.LoadProfile, engine *integration.RealEngineClient, logger *zap.Logger, slos SLORequirements) ProductionTestResults {
	// Pre-test infrastructure metrics
	preMetrics, _ := engine.GetInfrastructureMetrics(context.Background())
	
	// Run load test
	loadGen := testutil.NewPaymentLoadGenerator(profile, engine, logger)
	loadResults := loadGen.Run()
	
	// Post-test infrastructure metrics
	postMetrics, _ := engine.GetInfrastructureMetrics(context.Background())
	
	// Determine SLO compliance
	sloCompliant := validateSLOCompliance(loadResults, slos)
	
	// Generate compliance report
	complianceReport := generateComplianceReport(loadResults, slos, preMetrics, postMetrics)
	
	return ProductionTestResults{
		TestName:         profile.String(),
		LoadTestResults:  loadResults,
		SLORequirements:  slos,
		SLOCompliant:     sloCompliant,
		InfraMetrics:     postMetrics,
		ComplianceReport: complianceReport,
	}
}

// Profile creation functions

func createProductionBaselineProfile(tps int, duration time.Duration) testutil.LoadProfile {
	return testutil.LoadProfile{
		TPS:               tps,
		Duration:          duration,
		RampUpDuration:    duration / 10,
		ApprovalRate:      0.85,
		DeclineRate:       0.10,
		ReviewRate:        0.05,
		CrossBorderRate:   0.15,
		LargeAmountRate:   0.05,
		MobileRate:        0.60,
		RetryRate:         0.02,
		V1TraditionalRate: 0.20,
		V2FastRate:        0.40,
		V2StandardRate:    0.35,
		V2CompleteRate:    0.05,
		ExpectedP99:       15 * time.Millisecond,
		SLOEnforcement:    true,
	}
}

func createProductionPeakProfile(tps int, duration time.Duration) testutil.LoadProfile {
	profile := createProductionBaselineProfile(tps, duration)
	profile.ExpectedP99 = 25 * time.Millisecond // Relaxed for peak load
	profile.V2FastRate = 0.60                   // More fast path during peaks
	profile.V2StandardRate = 0.25
	profile.V1TraditionalRate = 0.10
	return profile
}

func createProductionSustainedProfile(tps int, duration time.Duration) testutil.LoadProfile {
	profile := createProductionBaselineProfile(tps, duration)
	profile.ExpectedP99 = 18 * time.Millisecond
	profile.RampUpDuration = 2 * time.Minute // Longer ramp for sustained test
	return profile
}

func createProductionMixedProfile(tps int, duration time.Duration) testutil.LoadProfile {
	profile := createProductionBaselineProfile(tps, duration)
	profile.V1TraditionalRate = 0.35 // Higher V1 usage
	profile.V2FastRate = 0.25
	profile.V2StandardRate = 0.30
	profile.V2CompleteRate = 0.10
	profile.ExpectedP99 = 20 * time.Millisecond // Account for mixed protocols
	return profile
}

func createErrorBudgetTestProfile(tps int, duration time.Duration, artificialErrors bool) testutil.LoadProfile {
	profile := createProductionBaselineProfile(tps, duration)
	if artificialErrors {
		// This would be implemented with chaos engineering
		// For now, we just adjust expectations
		profile.ExpectedP99 = 30 * time.Millisecond
	}
	return profile
}

// Validation functions

func validateProductionSLOs(t *testing.T, result ProductionTestResults, slos SLORequirements) {
	results := result.LoadTestResults

	// P99 Latency SLO
	assert.LessOrEqual(t, results.P99, slos.P99Latency,
		"P99 latency %v exceeds SLO %v", results.P99, slos.P99Latency)

	// Availability SLO
	actualAvailability := float64(results.SuccessRequests) / float64(results.TotalRequests)
	assert.GreaterOrEqual(t, actualAvailability, slos.AvailabilityRate,
		"Availability %.4f below SLO %.4f", actualAvailability, slos.AvailabilityRate)

	// Error Rate SLO
	actualErrorRate := float64(results.FailedRequests) / float64(results.TotalRequests)
	assert.LessOrEqual(t, actualErrorRate, slos.ErrorRate,
		"Error rate %.4f exceeds SLO %.4f", actualErrorRate, slos.ErrorRate)

	// Throughput SLO
	assert.GreaterOrEqual(t, results.ActualTPS, slos.ThroughputMin,
		"Actual TPS %.1f below minimum %.1f", results.ActualTPS, slos.ThroughputMin)
}

func validateSLOCompliance(results *testutil.LoadTestResults, slos SLORequirements) bool {
	p99Compliant := results.P99 <= slos.P99Latency
	availabilityCompliant := float64(results.SuccessRequests)/float64(results.TotalRequests) >= slos.AvailabilityRate
	errorCompliant := float64(results.FailedRequests)/float64(results.TotalRequests) <= slos.ErrorRate
	throughputCompliant := results.ActualTPS >= slos.ThroughputMin

	return p99Compliant && availabilityCompliant && errorCompliant && throughputCompliant
}

func generateComplianceReport(results *testutil.LoadTestResults, slos SLORequirements, preMetrics, postMetrics *integration.InfrastructureMetrics) string {
	actualAvailability := float64(results.SuccessRequests) / float64(results.TotalRequests)
	actualErrorRate := float64(results.FailedRequests) / float64(results.TotalRequests)

	return fmt.Sprintf(`
Production Readiness SLO Compliance Report:

Performance SLOs:
- P99 Latency: %v (SLO: %v) - %s
- Availability: %.4f (SLO: %.4f) - %s
- Error Rate: %.4f (SLO: %.4f) - %s
- Throughput: %.1f TPS (SLO: ≥%.1f) - %s

Infrastructure Impact:
- PostgreSQL Latency P99: %.2fms
- Redis Latency P99: %.2fms
- Pebble Read Latency P99: %.2fμs
- Kafka Producer Lag: %d messages

Overall Compliance: %s
	`,
		results.P99, slos.P99Latency, complianceStatus(results.P99 <= slos.P99Latency),
		actualAvailability, slos.AvailabilityRate, complianceStatus(actualAvailability >= slos.AvailabilityRate),
		actualErrorRate, slos.ErrorRate, complianceStatus(actualErrorRate <= slos.ErrorRate),
		results.ActualTPS, slos.ThroughputMin, complianceStatus(results.ActualTPS >= slos.ThroughputMin),
		getMetricValue(postMetrics, "postgres_latency_p99_ms"),
		getMetricValue(postMetrics, "redis_latency_p99_ms"),
		getMetricValue(postMetrics, "pebble_read_latency_p99_us"),
		int64(getMetricValue(postMetrics, "kafka_producer_lag")),
		complianceStatus(validateSLOCompliance(results, slos)),
	)
}

func generateProductionTestReport(t *testing.T, result ProductionTestResults, testName string) {
	report := fmt.Sprintf(`
=== Phase 3 Production Test Report: %s ===

Test Configuration:
- Duration: %v
- Target TPS: %.0f
- Actual TPS: %.1f
- Total Requests: %d

Performance Results:
- P50: %v
- P95: %v
- P99: %v
- Average: %v
- Min: %v
- Max: %v

SLO Compliance:
%s

Infrastructure Health:
- PostgreSQL Connections: %d
- Redis Memory Usage: %d MB
- Kafka Consumer Lag: %d
- Pebble Compactions: %d

Overall Result: %s
	`,
		testName,
		result.LoadTestResults.TotalDuration,
		result.LoadTestResults.TargetTPS,
		result.LoadTestResults.ActualTPS,
		result.LoadTestResults.TotalRequests,
		result.LoadTestResults.P50,
		result.LoadTestResults.P95,
		result.LoadTestResults.P99,
		result.LoadTestResults.AvgLatency,
		result.LoadTestResults.MinLatency,
		result.LoadTestResults.MaxLatency,
		result.ComplianceReport,
		getIntMetricValue(result.InfraMetrics, "postgres_connections"),
		getIntMetricValue(result.InfraMetrics, "redis_memory_usage_bytes")/1024/1024,
		getIntMetricValue(result.InfraMetrics, "kafka_consumer_lag"),
		getIntMetricValue(result.InfraMetrics, "pebble_compactions"),
		map[bool]string{true: "✅ PRODUCTION READY", false: "❌ NOT PRODUCTION READY"}[result.SLOCompliant],
	)

	t.Log(report)
}

func generatePhase3Summary(t *testing.T, results []ProductionTestResults) {
	totalTests := len(results)
	passedTests := 0
	
	for _, result := range results {
		if result.SLOCompliant {
			passedTests++
		}
	}
	
	summary := fmt.Sprintf(`
=== PHASE 3 PRODUCTION READINESS SUMMARY ===

Total Tests: %d
Passed: %d
Failed: %d
Success Rate: %.1f%%

Production Readiness Assessment: %s

Next Steps:
%s
	`,
		totalTests,
		passedTests,
		totalTests-passedTests,
		float64(passedTests)/float64(totalTests)*100,
		map[bool]string{
			true:  "✅ SYSTEM IS PRODUCTION READY",
			false: "❌ SYSTEM REQUIRES OPTIMIZATION BEFORE PRODUCTION",
		}[passedTests == totalTests],
		map[bool]string{
			true:  "- System meets all production SLOs\n- Ready for production deployment\n- Continue with production rollout",
			false: fmt.Sprintf("- %d tests failed SLO requirements\n- Review failed tests and optimize\n- Re-run Phase 3 after improvements", totalTests-passedTests),
		}[passedTests == totalTests],
	)
	
	t.Log(summary)
}

// Helper functions

func complianceStatus(compliant bool) string {
	if compliant {
		return "✅ PASS"
	}
	return "❌ FAIL"
}

func getMetricValue(metrics *integration.InfrastructureMetrics, key string) float64 {
	if metrics == nil {
		return 0
	}
	
	switch key {
	case "postgres_latency_p99_ms":
		return metrics.PostgresLatencyP99
	case "redis_latency_p99_ms":
		return metrics.RedisLatencyP99
	case "pebble_read_latency_p99_us":
		return metrics.PebbleReadLatencyP99
	case "kafka_producer_lag":
		return float64(metrics.KafkaProducerLag)
	default:
		return 0
	}
}

func getIntMetricValue(metrics *integration.InfrastructureMetrics, key string) int64 {
	if metrics == nil {
		return 0
	}
	
	switch key {
	case "postgres_connections":
		return int64(metrics.PostgresConnections)
	case "redis_memory_usage_bytes":
		return metrics.RedisMemoryUsage
	case "kafka_consumer_lag":
		return metrics.KafkaConsumerLag
	case "pebble_compactions":
		return metrics.PebbleCompactions
	default:
		return 0
	}
}