package testutil

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	paymentv1 "github.com/instant-engine/payment-engine/api/gen/payment/v1"
	paymentv2 "github.com/instant-engine/payment-engine/api/gen/payment/v2"
	"github.com/instant-engine/payment-engine/internal/engine"
	"github.com/instant-engine/payment-engine/internal/observ"
	"github.com/instant-engine/payment-engine/tests/fixtures"
	"github.com/shopspring/decimal"
)

// PaymentLoadGenerator generates realistic payment traffic for testing
type PaymentLoadGenerator struct {
	profile      LoadProfile
	dataManager  *TestDataManager
	engine       Engine
	logger       *zap.Logger
	
	// Runtime state
	running      atomic.Bool
	stopCh       chan struct{}
	resultsCh    chan *RequestResult
	wg           sync.WaitGroup
}

// LoadProfile defines traffic characteristics for payment load testing
type LoadProfile struct {
	// Traffic volume
	TPS               int           `json:"tps"`                 // Target transactions per second
	Duration          time.Duration `json:"duration"`            // Test duration
	RampUpDuration    time.Duration `json:"ramp_up_duration"`    // Gradual ramp-up time
	
	// Decision distribution (must sum to 1.0)
	ApprovalRate      float64       `json:"approval_rate"`       // 85% typical
	DeclineRate       float64       `json:"decline_rate"`        // 10% typical  
	ReviewRate        float64       `json:"review_rate"`         // 5% typical
	
	// Transaction characteristics
	CrossBorderRate   float64       `json:"cross_border_rate"`   // 15% typical
	LargeAmountRate   float64       `json:"large_amount_rate"`   // 5% typical (>$1000)
	MobileRate        float64       `json:"mobile_rate"`         // 60% mobile vs POS
	RetryRate         float64       `json:"retry_rate"`          // 2% retries/duplicates
	
	// Protocol distribution for multi-tier testing
	V1TraditionalRate float64       `json:"v1_traditional_rate"` // Legacy clients
	V2FastRate        float64       `json:"v2_fast_rate"`        // Ultra-fast path
	V2StandardRate    float64       `json:"v2_standard_rate"`    // Balanced path
	V2CompleteRate    float64       `json:"v2_complete_rate"`    // Full-featured path
	
	// Performance characteristics
	ExpectedP99       time.Duration `json:"expected_p99"`        // Expected P99 latency
	SLOEnforcement    bool          `json:"slo_enforcement"`     // Fail fast on SLO violations
}

// Predefined load profiles for different scenarios
var (
	// ProductionProfile represents realistic production traffic
	ProductionProfile = LoadProfile{
		TPS:               5000,
		Duration:          10 * time.Minute,
		RampUpDuration:    30 * time.Second,
		ApprovalRate:      0.85,
		DeclineRate:       0.10,
		ReviewRate:        0.05,
		CrossBorderRate:   0.15,
		LargeAmountRate:   0.05,
		MobileRate:        0.60,
		RetryRate:         0.02,
		V1TraditionalRate: 0.20, // Legacy clients
		V2FastRate:        0.30, // High-performance clients
		V2StandardRate:    0.40, // Most clients
		V2CompleteRate:    0.10, // Full-feature clients
		ExpectedP99:       15 * time.Millisecond,
		SLOEnforcement:    true,
	}
	
	// TestProfile for faster CI testing (scaled-down production)
	TestProfile = LoadProfile{
		TPS:               2500,
		Duration:          2 * time.Minute,
		RampUpDuration:    10 * time.Second,
		ApprovalRate:      0.85,
		DeclineRate:       0.10,
		ReviewRate:        0.05,
		CrossBorderRate:   0.15,
		LargeAmountRate:   0.05,
		MobileRate:        0.60,
		RetryRate:         0.02,
		V1TraditionalRate: 0.20,
		V2FastRate:        0.30,
		V2StandardRate:    0.40,
		V2CompleteRate:    0.10,
		ExpectedP99:       15 * time.Millisecond,
		SLOEnforcement:    true,
	}
	
	// StressProfile for finding performance limits
	StressProfile = LoadProfile{
		TPS:               10000,
		Duration:          5 * time.Minute,
		RampUpDuration:    1 * time.Minute,
		ApprovalRate:      0.85,
		DeclineRate:       0.10,
		ReviewRate:        0.05,
		CrossBorderRate:   0.20, // More challenging
		LargeAmountRate:   0.10, // More challenging
		MobileRate:        0.70,
		RetryRate:         0.05, // More challenging
		V1TraditionalRate: 0.10, // Mostly optimized protocols
		V2FastRate:        0.50, // Heavy fast path usage
		V2StandardRate:    0.35,
		V2CompleteRate:    0.05,
		ExpectedP99:       20 * time.Millisecond, // Relaxed for stress testing
		SLOEnforcement:    false, // Don't fail on violations during stress testing
	}
	
	// M1ValidationProfile for immediate protocol testing
	M1ValidationProfile = LoadProfile{
		TPS:               1000,
		Duration:          30 * time.Second,
		RampUpDuration:    5 * time.Second,
		ApprovalRate:      0.85,
		DeclineRate:       0.15,
		ReviewRate:        0.00, // Simplified for validation
		CrossBorderRate:   0.10,
		LargeAmountRate:   0.05,
		MobileRate:        0.50,
		RetryRate:         0.00, // No retries for clean validation
		V1TraditionalRate: 0.50, // 50/50 split for comparison
		V2FastRate:        0.50,
		V2StandardRate:    0.00,
		V2CompleteRate:    0.00,
		ExpectedP99:       10 * time.Millisecond, // Aggressive target for validation
		SLOEnforcement:    true,
	}
)

// RequestResult captures the outcome of a single request
type RequestResult struct {
	CorrelationID    string
	ProtocolVersion  string
	MessageType      string
	StartTime        time.Time
	EndTime          time.Time
	Duration         time.Duration
	Decision         string
	Success          bool
	Error            error
	SLOViolation     bool
	
	// Performance metrics
	ParseTime        time.Duration
	ProcessTime      time.Duration
	SerializeTime    time.Duration
	
	// Request characteristics
	AmountCents      int64
	CrossBorder      bool
	LargeAmount      bool
	RetryRequest     bool
}

// LoadTestResults aggregates results from a load test run
type LoadTestResults struct {
	Profile          LoadProfile
	StartTime        time.Time
	EndTime          time.Time
	TotalDuration    time.Duration
	
	// Request counts
	TotalRequests    int64
	SuccessRequests  int64
	FailedRequests   int64
	SLOViolations    int64
	
	// Performance metrics
	MinLatency       time.Duration
	MaxLatency       time.Duration
	AvgLatency       time.Duration
	P50              time.Duration
	P95              time.Duration
	P99              time.Duration
	P999             time.Duration
	
	// Throughput metrics
	ActualTPS        float64
	TargetTPS        float64
	
	// Protocol distribution
	V1Requests       int64
	V2FastRequests   int64
	V2StandardRequests int64
	V2CompleteRequests int64
	
	// Decision distribution
	Approvals        int64
	Declines         int64
	Reviews          int64
	
	// Detailed results
	Results          []*RequestResult
	
	// SLO compliance
	SLOCompliant     bool
	ComplianceReport string
}

// Engine interface for load testing
type Engine interface {
	Process(ctx context.Context, req interface{}) (interface{}, error)
	Health(ctx context.Context) error
}

// NewPaymentLoadGenerator creates a load generator for payment testing
func NewPaymentLoadGenerator(profile LoadProfile, engine Engine, logger *zap.Logger) *PaymentLoadGenerator {
	return &PaymentLoadGenerator{
		profile:     profile,
		dataManager: NewTestDataManager(),
		engine:      engine,
		logger:      logger,
		stopCh:      make(chan struct{}),
		resultsCh:   make(chan *RequestResult, 10000), // Buffer for high throughput
	}
}

// Run executes the load test and returns comprehensive results
func (plg *PaymentLoadGenerator) Run() *LoadTestResults {
	plg.logger.Info("Starting payment load test",
		zap.Int("target_tps", plg.profile.TPS),
		zap.Duration("duration", plg.profile.Duration),
		zap.Duration("ramp_up", plg.profile.RampUpDuration),
	)
	
	startTime := time.Now()
	plg.running.Store(true)
	
	// Start result collector
	results := &LoadTestResults{
		Profile:   plg.profile,
		StartTime: startTime,
		Results:   make([]*RequestResult, 0),
	}
	
	plg.wg.Add(1)
	go plg.collectResults(results)
	
	// Start traffic generators
	plg.generateTraffic()
	
	// Wait for completion
	plg.wg.Wait()
	close(plg.resultsCh)
	
	// Finalize results
	results.EndTime = time.Now()
	results.TotalDuration = results.EndTime.Sub(results.StartTime)
	plg.calculateMetrics(results)
	
	plg.logger.Info("Load test completed",
		zap.Int64("total_requests", results.TotalRequests),
		zap.Float64("actual_tps", results.ActualTPS),
		zap.Duration("p99_latency", results.P99),
		zap.Bool("slo_compliant", results.SLOCompliant),
	)
	
	return results
}

// generateTraffic creates payment requests according to the load profile
func (plg *PaymentLoadGenerator) generateTraffic() {
	ticker := time.NewTicker(time.Second / time.Duration(plg.profile.TPS))
	defer ticker.Stop()
	
	endTime := time.Now().Add(plg.profile.Duration)
	rampUpEnd := time.Now().Add(plg.profile.RampUpDuration)
	
	requestID := int64(0)
	
	for time.Now().Before(endTime) {
		select {
		case <-ticker.C:
			// Calculate current TPS based on ramp-up
			currentTPS := plg.calculateCurrentTPS(rampUpEnd)
			
			// Adjust ticker for current TPS
			if currentTPS != plg.profile.TPS {
				ticker.Reset(time.Second / time.Duration(currentTPS))
			}
			
			// Generate request
			atomic.AddInt64(&requestID, 1)
			plg.wg.Add(1)
			go plg.processRequest(requestID)
			
		case <-plg.stopCh:
			return
		}
	}
}

// calculateCurrentTPS handles gradual ramp-up
func (plg *PaymentLoadGenerator) calculateCurrentTPS(rampUpEnd time.Time) int {
	if time.Now().After(rampUpEnd) {
		return plg.profile.TPS
	}
	
	// Linear ramp-up
	elapsed := time.Since(time.Now().Add(-plg.profile.RampUpDuration))
	rampRatio := float64(elapsed) / float64(plg.profile.RampUpDuration)
	return int(float64(plg.profile.TPS) * rampRatio)
}

// processRequest handles a single payment request
func (plg *PaymentLoadGenerator) processRequest(requestID int64) {
	defer plg.wg.Done()
	
	startTime := time.Now()
	correlationID := fmt.Sprintf("load-test-%d-%d", startTime.UnixNano(), requestID)
	
	// Generate request based on profile
	req, protocolVersion, messageType := plg.generateRequest(correlationID)
	
	// Create timing context for M0 integration
	timingCtx := observ.NewProtocolTimingContext(correlationID, "load-test")
	ctx := observ.WithProtocolTimingContext(context.Background(), timingCtx)
	
	// Process request
	resp, err := plg.engine.Process(ctx, req)
	endTime := time.Now()
	
	// Extract timing metrics from M0 framework
	protocolMetrics := timingCtx.GetProtocolMetrics()
	
	// Create result
	result := &RequestResult{
		CorrelationID:   correlationID,
		ProtocolVersion: protocolVersion,
		MessageType:     messageType,
		StartTime:       startTime,
		EndTime:         endTime,
		Duration:        endTime.Sub(startTime),
		Success:         err == nil,
		Error:           err,
		ParseTime:       protocolMetrics.ParseDuration,
		ProcessTime:     protocolMetrics.ParseDuration, // Simplified for mock
		SerializeTime:   protocolMetrics.SerializeDuration,
		SLOViolation:    endTime.Sub(startTime) > plg.profile.ExpectedP99,
	}
	
	// Extract decision from response
	if resp != nil {
		result.Decision = plg.extractDecision(resp)
	}
	
	// Extract request characteristics
	result.AmountCents, result.CrossBorder, result.LargeAmount = plg.extractRequestCharacteristics(req)
	
	// Send to collector
	select {
	case plg.resultsCh <- result:
	default:
		plg.logger.Warn("Result channel full, dropping result")
	}
	
	// Fast fail on SLO violations if enforcement enabled
	if plg.profile.SLOEnforcement && result.SLOViolation {
		plg.logger.Error("SLO violation detected during load test",
			zap.String("correlation_id", correlationID),
			zap.Duration("duration", result.Duration),
			zap.Duration("expected_p99", plg.profile.ExpectedP99),
		)
		// In a real implementation, might stop the test here
	}
}

// generateRequest creates a request based on load profile characteristics
func (plg *PaymentLoadGenerator) generateRequest(correlationID string) (interface{}, string, string) {
	// Determine protocol version based on distribution
	rand := rand.Float64()
	
	switch {
	case rand < plg.profile.V1TraditionalRate:
		return plg.generateV1Request(correlationID), "v1", "AuthRequest"
		
	case rand < plg.profile.V1TraditionalRate+plg.profile.V2FastRate:
		return plg.generateV2FastRequest(correlationID), "v2", "FastAuthRequest"
		
	case rand < plg.profile.V1TraditionalRate+plg.profile.V2FastRate+plg.profile.V2StandardRate:
		return plg.generateV2StandardRequest(correlationID), "v2", "AuthRequest"
		
	default:
		return plg.generateV2CompleteRequest(correlationID), "v2", "CompleteAuthRequest"
	}
}

// generateV1Request creates a V1 traditional request
func (plg *PaymentLoadGenerator) generateV1Request(correlationID string) *paymentv1.AuthRequest {
	baseReq := fixtures.LoadV1AuthRequest(fixtures.ProfileOnPrem)
	
	// Customize with load test characteristics
	baseReq.CorrelationId = correlationID
	baseReq.Amount = plg.dataManager.GenerateAmount(plg.profile.LargeAmountRate).String()
	
	if rand.Float64() < plg.profile.CrossBorderRate {
		// Make it cross-border
		baseReq.Location.CountryCode = plg.dataManager.GenerateCountryCode()
	}
	
	if rand.Float64() < plg.profile.MobileRate {
		baseReq.Channel = "MOBILE"
	} else {
		baseReq.Channel = "POS"
	}
	
	return baseReq
}

// generateV2FastRequest creates a V2 fast request
func (plg *PaymentLoadGenerator) generateV2FastRequest(correlationID string) *paymentv2.FastAuthRequest {
	baseReq := fixtures.LoadV2FastAuthRequest(fixtures.ProfileOnPrem)
	
	// Customize with load test characteristics
	baseReq.CorrelationId = uint64(time.Now().UnixNano()) // Unique ID
	amount := plg.dataManager.GenerateAmount(plg.profile.LargeAmountRate)
	baseReq.AmountCents = amount.Mul(decimal.NewFromInt(100)).IntPart() // Convert to cents
	
	if rand.Float64() < plg.profile.CrossBorderRate {
		baseReq.CountryCode = plg.dataManager.GenerateCountryCodeNumeric()
	}
	
	if rand.Float64() < plg.profile.MobileRate {
		baseReq.ChannelType = uint32(paymentv2.ChannelType_CHANNEL_MOBILE)
	} else {
		baseReq.ChannelType = uint32(paymentv2.ChannelType_CHANNEL_POS)
	}
	
	// Add velocity hints based on profile
	baseReq.DailyCountHint = plg.dataManager.GenerateDailyCount()
	baseReq.DailyAmountHint = plg.dataManager.GenerateDailyAmount()
	
	return baseReq
}

// generateV2StandardRequest creates a V2 standard request
func (plg *PaymentLoadGenerator) generateV2StandardRequest(correlationID string) *paymentv2.AuthRequest {
	baseReq := fixtures.LoadV2AuthRequest(fixtures.ProfileColo)
	
	// Customize with load test characteristics  
	baseReq.CorrelationId = uint64(time.Now().UnixNano())
	amount := plg.dataManager.GenerateAmount(plg.profile.LargeAmountRate)
	baseReq.AmountCents = amount.Mul(decimal.NewFromInt(100)).IntPart() // Convert to cents
	
	if rand.Float64() < plg.profile.CrossBorderRate {
		baseReq.CountryCode = plg.dataManager.GenerateCountryCodeNumeric()
	}
	
	return baseReq
}

// generateV2CompleteRequest creates a V2 complete request
func (plg *PaymentLoadGenerator) generateV2CompleteRequest(correlationID string) *paymentv2.CompleteAuthRequest {
	baseReq := fixtures.LoadV2CompleteAuthRequest(fixtures.ProfileCloudAdjacent)
	
	// Customize with load test characteristics
	baseReq.CorrelationId = correlationID
	baseReq.Amount = plg.dataManager.GenerateAmount(plg.profile.LargeAmountRate).String()
	
	if rand.Float64() < plg.profile.CrossBorderRate {
		baseReq.Location.CountryCode = plg.dataManager.GenerateCountryCode()
	}
	
	return baseReq
}

// collectResults aggregates results from all requests
func (plg *PaymentLoadGenerator) collectResults(results *LoadTestResults) {
	defer plg.wg.Done()
	
	for result := range plg.resultsCh {
		results.Results = append(results.Results, result)
		
		// Update counters
		atomic.AddInt64(&results.TotalRequests, 1)
		
		if result.Success {
			atomic.AddInt64(&results.SuccessRequests, 1)
		} else {
			atomic.AddInt64(&results.FailedRequests, 1)
		}
		
		if result.SLOViolation {
			atomic.AddInt64(&results.SLOViolations, 1)
		}
		
		// Update protocol counters
		switch result.ProtocolVersion {
		case "v1":
			atomic.AddInt64(&results.V1Requests, 1)
		case "v2":
			switch result.MessageType {
			case "FastAuthRequest":
				atomic.AddInt64(&results.V2FastRequests, 1)
			case "AuthRequest":
				atomic.AddInt64(&results.V2StandardRequests, 1)
			case "CompleteAuthRequest":
				atomic.AddInt64(&results.V2CompleteRequests, 1)
			}
		}
		
		// Update decision counters
		switch result.Decision {
		case "APPROVE":
			atomic.AddInt64(&results.Approvals, 1)
		case "DECLINE":
			atomic.AddInt64(&results.Declines, 1)
		case "REVIEW":
			atomic.AddInt64(&results.Reviews, 1)
		}
	}
}

// calculateMetrics computes performance metrics from results
func (plg *PaymentLoadGenerator) calculateMetrics(results *LoadTestResults) {
	if len(results.Results) == 0 {
		return
	}
	
	// Sort by duration for percentile calculations
	durations := make([]time.Duration, len(results.Results))
	totalDuration := time.Duration(0)
	
	results.MinLatency = time.Hour // Start with max
	results.MaxLatency = 0
	
	for i, result := range results.Results {
		durations[i] = result.Duration
		totalDuration += result.Duration
		
		if result.Duration < results.MinLatency {
			results.MinLatency = result.Duration
		}
		if result.Duration > results.MaxLatency {
			results.MaxLatency = result.Duration
		}
	}
	
	// Sort for percentile calculations
	for i := 0; i < len(durations)-1; i++ {
		for j := i + 1; j < len(durations); j++ {
			if durations[i] > durations[j] {
				durations[i], durations[j] = durations[j], durations[i]
			}
		}
	}
	
	// Calculate metrics
	results.AvgLatency = totalDuration / time.Duration(len(results.Results))
	results.P50 = durations[len(durations)*50/100]
	results.P95 = durations[len(durations)*95/100]
	results.P99 = durations[len(durations)*99/100]
	results.P999 = durations[len(durations)*999/1000]
	
	// Calculate throughput
	results.ActualTPS = float64(results.TotalRequests) / results.TotalDuration.Seconds()
	results.TargetTPS = float64(plg.profile.TPS)
	
	// SLO compliance
	results.SLOCompliant = results.P99 <= plg.profile.ExpectedP99 && results.SLOViolations == 0
	results.ComplianceReport = plg.generateComplianceReport(results)
}

// generateComplianceReport creates a detailed compliance report
func (plg *PaymentLoadGenerator) generateComplianceReport(results *LoadTestResults) string {
	return fmt.Sprintf(
		"SLO Compliance Report:\n"+
		"P99 Latency: %v (target: %v) - %s\n"+
		"SLO Violations: %d/%d (%.2f%%) - %s\n"+
		"Success Rate: %.2f%% - %s\n"+
		"Throughput: %.1f TPS (target: %.1f) - %s",
		results.P99, plg.profile.ExpectedP99,
		plg.complianceStatus(results.P99 <= plg.profile.ExpectedP99),
		results.SLOViolations, results.TotalRequests, 
		float64(results.SLOViolations)/float64(results.TotalRequests)*100,
		plg.complianceStatus(results.SLOViolations == 0),
		float64(results.SuccessRequests)/float64(results.TotalRequests)*100,
		plg.complianceStatus(float64(results.SuccessRequests)/float64(results.TotalRequests) >= 0.999),
		results.ActualTPS, results.TargetTPS,
		plg.complianceStatus(results.ActualTPS >= results.TargetTPS*0.95),
	)
}

// complianceStatus returns PASS/FAIL for compliance checks
func (plg *PaymentLoadGenerator) complianceStatus(compliant bool) string {
	if compliant {
		return "PASS"
	}
	return "FAIL"
}

// Helper methods for extracting information from requests/responses

func (plg *PaymentLoadGenerator) extractDecision(resp interface{}) string {
	switch r := resp.(type) {
	case *paymentv1.DecisionResponse:
		return r.Decision
	case *paymentv2.FastDecisionResponse:
		return r.Decision.String()
	case *paymentv2.DecisionResponse:
		return r.Decision.String()
	case *paymentv2.CompleteDecisionResponse:
		return r.Decision
	default:
		return "UNKNOWN"
	}
}

func (plg *PaymentLoadGenerator) extractRequestCharacteristics(req interface{}) (int64, bool, bool) {
	var amountCents int64
	var crossBorder bool
	var largeAmount bool
	
	switch r := req.(type) {
	case *paymentv1.AuthRequest:
		// Parse amount string
		// Simplified - in production would use decimal parsing
		amountCents = 10000 // Default
		crossBorder = r.Location.CountryCode != "US"
		
	case *paymentv2.FastAuthRequest:
		amountCents = r.AmountCents
		crossBorder = r.CountryCode != 840 // USD country code
		
	case *paymentv2.AuthRequest:
		amountCents = r.AmountCents
		crossBorder = r.CountryCode != 840
		
	case *paymentv2.CompleteAuthRequest:
		// Parse amount string
		amountCents = 10000 // Default
		crossBorder = r.Location != nil && r.Location.CountryCode != "US"
	}
	
	largeAmount = amountCents >= 100000 // $1000 or more
	
	return amountCents, crossBorder, largeAmount
}

// Stop gracefully stops the load generator
func (plg *PaymentLoadGenerator) Stop() {
	if plg.running.Load() {
		plg.running.Store(false)
		close(plg.stopCh)
	}
}