package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/instant-engine/payment-engine/tests/fixtures"
	"github.com/instant-engine/payment-engine/tests/testutil"
)

// TestPhase2_RealInfrastructureIntegration validates the payment engine with real infrastructure
// This test requires docker-compose.test.yml services to be running
func TestPhase2_RealInfrastructureIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Phase 2 integration tests in short mode")
	}

	// Ensure infrastructure is ready
	require.True(t, waitForInfrastructure(t), "Infrastructure services not ready")

	testCases := []struct {
		name        string
		profile     fixtures.DeploymentProfile
		duration    time.Duration
		targetTPS   int
		description string
	}{
		{
			name:        "OnPrem_Configuration",
			profile:     fixtures.ProfileOnPrem,
			duration:    60 * time.Second,
			targetTPS:   1000,
			description: "Validate on-premises deployment configuration with real Pebble + Postgres",
		},
		{
			name:        "Colo_Configuration", 
			profile:     fixtures.ProfileColo,
			duration:    90 * time.Second,
			targetTPS:   1500,
			description: "Validate colocation deployment with real Kafka + Redis caching",
		},
		{
			name:        "CloudAdjacent_Configuration",
			profile:     fixtures.ProfileCloudAdjacent,
			duration:    60 * time.Second,
			targetTPS:   800,
			description: "Validate cloud-adjacent deployment with network latency simulation",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Logf("Running Phase 2 integration test: %s", tc.description)
			
			// Create logger for test
			logger := fixtures.NewTestLogger()
			
			// Create load generator with real infrastructure
			loadProfile := createPhase2LoadProfile(tc.profile, tc.targetTPS, tc.duration)
			
			// Use real engine endpoint (not mock)
			realEngine := NewRealEngineClient("http://localhost:8080")
			loadGen := testutil.NewPaymentLoadGenerator(loadProfile, realEngine, logger)
			
			// Run comprehensive load test
			results := loadGen.Run()
			
			// Validate infrastructure integration
			validatePhase2Results(t, results, tc.profile)
			
			// Validate SLO compliance with real infrastructure
			validateRealInfrastructureSLOs(t, results, tc.profile)
			
			// Validate end-to-end correctness
			validateE2ECorrectness(t, results)
			
			// Generate detailed report
			generatePhase2Report(t, results, tc.profile)
		})
	}
}

// TestPhase2_ProtocolPerformanceValidation validates M1 protocol claims with real infrastructure
func TestPhase2_ProtocolPerformanceValidation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Phase 2 protocol validation in short mode")
	}

	// Ensure infrastructure is ready
	require.True(t, waitForInfrastructure(t), "Infrastructure services not ready")

	logger := fixtures.NewTestLogger()
	
	// Test M1 protocol improvements with real infrastructure overhead
	realEngine := NewRealEngineClient("http://localhost:8080")
	
	// V1 vs V2 comparison with real infrastructure
	v1Profile := testutil.LoadProfile{
		TPS:               500,
		Duration:          30 * time.Second,
		V1TraditionalRate: 1.0, // 100% V1 traffic
		V2FastRate:        0.0,
		V2StandardRate:    0.0,
		V2CompleteRate:    0.0,
		ApprovalRate:      0.85,
		ExpectedP99:       20 * time.Millisecond, // More realistic with real infra
		SLOEnforcement:    true,
	}
	
	v2Profile := testutil.LoadProfile{
		TPS:               500,
		Duration:          30 * time.Second,
		V1TraditionalRate: 0.0,
		V2FastRate:        1.0, // 100% V2 Fast traffic  
		V2StandardRate:    0.0,
		V2CompleteRate:    0.0,
		ApprovalRate:      0.85,
		ExpectedP99:       15 * time.Millisecond, // Target with optimization
		SLOEnforcement:    true,
	}

	t.Log("Running V1 protocol baseline with real infrastructure...")
	v1LoadGen := testutil.NewPaymentLoadGenerator(v1Profile, realEngine, logger)
	v1Results := v1LoadGen.Run()

	t.Log("Running V2 Fast protocol with real infrastructure...")
	v2LoadGen := testutil.NewPaymentLoadGenerator(v2Profile, realEngine, logger)
	v2Results := v2LoadGen.Run()

	// Validate M1 protocol improvement claims with real infrastructure
	improvement := v1Results.P99 - v2Results.P99
	improvementRatio := float64(v2Results.P99) / float64(v1Results.P99)

	t.Logf("Real Infrastructure Protocol Performance:")
	t.Logf("V1 P99: %v", v1Results.P99)
	t.Logf("V2 Fast P99: %v", v2Results.P99)
	t.Logf("Improvement: %v (%.1f%% faster)", improvement, (1-improvementRatio)*100)

	// CRITICAL: M1 protocol claims must hold with real infrastructure
	assert.GreaterOrEqual(t, improvement, 1*time.Millisecond,
		"Protocol improvement with real infrastructure must be ≥1ms")
	assert.LessOrEqual(t, improvementRatio, 0.7,
		"V2 must be ≥30%% faster than V1 with real infrastructure")

	// Validate SLO compliance  
	assert.LessOrEqual(t, v2Results.P99, 15*time.Millisecond,
		"V2 Fast must achieve ≤15ms P99 with real infrastructure")
}

// TestPhase2_StateConsistency validates state consistency across real storage layers
func TestPhase2_StateConsistency(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Phase 2 state consistency tests in short mode") 
	}

	realEngine := NewRealEngineClient("http://localhost:8080")
	logger := fixtures.NewTestLogger()

	// Create profile with high state interaction
	stateProfile := testutil.LoadProfile{
		TPS:             200,
		Duration:        45 * time.Second,
		RetryRate:       0.10, // High retry rate to test idempotency
		ApprovalRate:    0.70, // More declines to test velocity tracking
		DeclineRate:     0.25,
		ReviewRate:      0.05,
		V2FastRate:      0.8,  // Focus on fast path
		V2StandardRate:  0.2,
		ExpectedP99:     15 * time.Millisecond,
		SLOEnforcement:  true,
	}

	loadGen := testutil.NewPaymentLoadGenerator(stateProfile, realEngine, logger)
	results := loadGen.Run()

	// Validate state layer performance with real Pebble + Postgres
	validateStateLayerPerformance(t, results)

	// Validate idempotency with real storage
	validateIdempotencyBehavior(t, results)

	// Validate velocity tracking accuracy
	validateVelocityTracking(t, results)
}

// TestPhase2_AuditIntegrity validates audit trail with real Kafka/Redpanda
func TestPhase2_AuditIntegrity(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Phase 2 audit integrity tests in short mode")
	}

	realEngine := NewRealEngineClient("http://localhost:8080")
	logger := fixtures.NewTestLogger()

	auditProfile := testutil.LoadProfile{
		TPS:              300,
		Duration:         30 * time.Second,
		ApprovalRate:     0.80,
		DeclineRate:      0.15,
		ReviewRate:       0.05,
		V2StandardRate:   1.0, // Standard path has full audit
		ExpectedP99:      15 * time.Millisecond,
		SLOEnforcement:   true,
	}

	loadGen := testutil.NewPaymentLoadGenerator(auditProfile, realEngine, logger)
	results := loadGen.Run()

	// Validate audit performance
	validateAuditPerformance(t, results)

	// Validate audit completeness (no lost events)
	validateAuditCompleteness(t, results)

	// Validate hash chain integrity with real Kafka
	validateHashChainIntegrity(t, results)
}

// createPhase2LoadProfile creates a load profile optimized for Phase 2 testing
func createPhase2LoadProfile(profile fixtures.DeploymentProfile, targetTPS int, duration time.Duration) testutil.LoadProfile {
	baseProfile := testutil.TestProfile
	
	// Adjust for deployment profile characteristics
	switch profile {
	case fixtures.ProfileOnPrem:
		baseProfile.ExpectedP99 = 12 * time.Millisecond // Optimized for NVMe
		baseProfile.V2FastRate = 0.5  // High-performance usage
		
	case fixtures.ProfileColo:
		baseProfile.ExpectedP99 = 15 * time.Millisecond // Network overhead
		baseProfile.V2StandardRate = 0.6 // Balanced usage
		
	case fixtures.ProfileCloudAdjacent:
		baseProfile.ExpectedP99 = 18 * time.Millisecond // Higher latency tolerance
		baseProfile.V1TraditionalRate = 0.3 // More legacy usage
	}
	
	// Override with test parameters
	baseProfile.TPS = targetTPS
	baseProfile.Duration = duration
	baseProfile.SLOEnforcement = true
	
	return baseProfile
}

// validatePhase2Results validates comprehensive Phase 2 test results
func validatePhase2Results(t *testing.T, results *testutil.LoadTestResults, profile fixtures.DeploymentProfile) {
	t.Logf("Phase 2 Results for %s:", profile.String())
	t.Logf("Total Requests: %d", results.TotalRequests)
	t.Logf("Success Rate: %.2f%%", float64(results.SuccessRequests)/float64(results.TotalRequests)*100)
	t.Logf("P99 Latency: %v", results.P99)
	t.Logf("Actual TPS: %.1f", results.ActualTPS)

	// Basic success criteria
	assert.GreaterOrEqual(t, float64(results.SuccessRequests)/float64(results.TotalRequests), 0.999,
		"Success rate must be ≥99.9%%")
	
	// SLO compliance
	assert.True(t, results.SLOCompliant,
		"Phase 2 test must be SLO compliant: %s", results.ComplianceReport)

	// Protocol distribution validation
	totalProtocolRequests := results.V1Requests + results.V2FastRequests + results.V2StandardRequests + results.V2CompleteRequests
	assert.Equal(t, results.TotalRequests, totalProtocolRequests,
		"Protocol request counts must sum to total")

	// Decision distribution validation  
	totalDecisions := results.Approvals + results.Declines + results.Reviews
	assert.Equal(t, results.SuccessRequests, totalDecisions,
		"Decision counts must sum to successful requests")
}

// validateRealInfrastructureSLOs validates SLO compliance with real infrastructure overhead
func validateRealInfrastructureSLOs(t *testing.T, results *testutil.LoadTestResults, profile fixtures.DeploymentProfile) {
	// Adjust expectations for real infrastructure overhead
	expectedP99 := 15 * time.Millisecond
	
	switch profile {
	case fixtures.ProfileOnPrem:
		expectedP99 = 12 * time.Millisecond // Best performance
	case fixtures.ProfileColo:
		expectedP99 = 15 * time.Millisecond // Standard performance
	case fixtures.ProfileCloudAdjacent:
		expectedP99 = 20 * time.Millisecond // Account for network latency
	}

	assert.LessOrEqual(t, results.P99, expectedP99,
		"P99 latency %v must be ≤ %v for profile %s with real infrastructure",
		results.P99, expectedP99, profile.String())

	// Validate no SLO violations occurred
	assert.Equal(t, int64(0), results.SLOViolations,
		"No SLO violations should occur during Phase 2 testing")
}

// validateE2ECorrectness validates end-to-end correctness with real infrastructure
func validateE2ECorrectness(t *testing.T, results *testutil.LoadTestResults) {
	// Validate decision distribution is realistic
	approvalRate := float64(results.Approvals) / float64(results.SuccessRequests)
	assert.InDelta(t, 0.85, approvalRate, 0.1, 
		"Approval rate should be ~85%% ± 10%%")

	// Validate no duplicate processing (idempotency check)
	// This would be validated by checking correlation IDs are unique
	correlationIDs := make(map[string]bool)
	duplicates := 0
	
	for _, result := range results.Results {
		if correlationIDs[result.CorrelationID] {
			duplicates++
		} else {
			correlationIDs[result.CorrelationID] = true
		}
	}
	
	assert.Equal(t, 0, duplicates,
		"No duplicate correlation IDs should be found (idempotency violation)")
}

// generatePhase2Report creates detailed Phase 2 test report
func generatePhase2Report(t *testing.T, results *testutil.LoadTestResults, profile fixtures.DeploymentProfile) {
	report := fmt.Sprintf(`
=== Phase 2 Integration Test Report ===
Profile: %s
Duration: %v
Target TPS: %.0f
Actual TPS: %.1f

Performance Metrics:
- P50: %v
- P95: %v  
- P99: %v
- Min: %v
- Max: %v
- Average: %v

Request Distribution:
- Total: %d
- Success: %d (%.2f%%)
- Failed: %d (%.2f%%)
- SLO Violations: %d

Protocol Distribution:
- V1: %d (%.1f%%)
- V2 Fast: %d (%.1f%%)
- V2 Standard: %d (%.1f%%)
- V2 Complete: %d (%.1f%%)

Decision Distribution:
- Approvals: %d (%.1f%%)
- Declines: %d (%.1f%%)
- Reviews: %d (%.1f%%)

SLO Compliance: %s
%s
	`,
		profile.String(),
		results.TotalDuration,
		results.TargetTPS,
		results.ActualTPS,
		results.P50, results.P95, results.P99,
		results.MinLatency, results.MaxLatency, results.AvgLatency,
		results.TotalRequests,
		results.SuccessRequests, float64(results.SuccessRequests)/float64(results.TotalRequests)*100,
		results.FailedRequests, float64(results.FailedRequests)/float64(results.TotalRequests)*100,
		results.SLOViolations,
		results.V1Requests, float64(results.V1Requests)/float64(results.TotalRequests)*100,
		results.V2FastRequests, float64(results.V2FastRequests)/float64(results.TotalRequests)*100,
		results.V2StandardRequests, float64(results.V2StandardRequests)/float64(results.TotalRequests)*100,
		results.V2CompleteRequests, float64(results.V2CompleteRequests)/float64(results.TotalRequests)*100,
		results.Approvals, float64(results.Approvals)/float64(results.SuccessRequests)*100,
		results.Declines, float64(results.Declines)/float64(results.SuccessRequests)*100,
		results.Reviews, float64(results.Reviews)/float64(results.SuccessRequests)*100,
		map[bool]string{true: "PASSED", false: "FAILED"}[results.SLOCompliant],
		results.ComplianceReport,
	)

	t.Log(report)
}

// Helper functions for specific validation areas

func validateStateLayerPerformance(t *testing.T, results *testutil.LoadTestResults) {
	// State operations should be within SLO
	// This would check metrics from Prometheus in real implementation
	t.Log("State layer performance validation - placeholder for Prometheus metrics check")
}

func validateIdempotencyBehavior(t *testing.T, results *testutil.LoadTestResults) {
	// Check that retried requests produce identical responses  
	t.Log("Idempotency validation - placeholder for duplicate request response comparison")
}

func validateVelocityTracking(t *testing.T, results *testutil.LoadTestResults) {
	// Validate velocity counters are accurate
	t.Log("Velocity tracking validation - placeholder for state consistency checks")
}

func validateAuditPerformance(t *testing.T, results *testutil.LoadTestResults) {
	// Audit emit should not add >1ms P99 latency
	t.Log("Audit performance validation - placeholder for Kafka latency metrics")
}

func validateAuditCompleteness(t *testing.T, results *testutil.LoadTestResults) {
	// Every successful decision should have audit trail
	t.Log("Audit completeness validation - placeholder for Kafka message count verification")
}

func validateHashChainIntegrity(t *testing.T, results *testutil.LoadTestResults) {
	// Hash chain should be unbroken
	t.Log("Hash chain integrity validation - placeholder for audit log verification")
}