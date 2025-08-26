package testutil

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	paymentv1 "github.com/instant-engine/payment-engine/api/gen/payment/v1"
	paymentv2 "github.com/instant-engine/payment-engine/api/gen/payment/v2"
	"github.com/instant-engine/payment-engine/internal/observ"
)

// MockEngine interface for testing
type MockEngine interface {
	Process(ctx context.Context, req interface{}) (interface{}, error)
	Health(ctx context.Context) error
}

// FastMockEngine provides predictable fast responses for performance testing
type FastMockEngine struct {
	baseLatency     time.Duration
	errorRate       float64
	approvalRate    float64
	rng             *rand.Rand
}

// NewFastMockEngine creates a mock engine optimized for fast responses
func NewFastMockEngine(baseLatency time.Duration) *FastMockEngine {
	return &FastMockEngine{
		baseLatency:  baseLatency,
		errorRate:    0.001, // 0.1% error rate
		approvalRate: 0.85,  // 85% approval rate
		rng:          rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Process simulates decision processing with realistic timing
func (me *FastMockEngine) Process(ctx context.Context, req interface{}) (interface{}, error) {
	// Simulate processing latency
	if me.baseLatency > 0 {
		time.Sleep(me.baseLatency)
	}

	// Simulate occasional errors
	if me.rng.Float64() < me.errorRate {
		return nil, errors.New("mock_engine_error_simulation")
	}

	// Generate decision based on request type
	return me.generateDecisionResponse(req), nil
}

// Health always returns healthy for testing
func (me *FastMockEngine) Health(ctx context.Context) error {
	return nil
}

// generateDecisionResponse creates appropriate response based on request type
func (me *FastMockEngine) generateDecisionResponse(req interface{}) interface{} {
	decision := me.generateDecision()
	reasonCode := me.generateReasonCode(decision)

	switch r := req.(type) {
	case *paymentv1.AuthRequest:
		return &paymentv1.DecisionResponse{
			CorrelationId: r.CorrelationId,
			Decision:      decision,
			ReasonCodes:   []string{reasonCode},
			Performance: &paymentv1.PerformanceMetrics{
				TotalTime: fmt.Sprintf("%.3fms", float64(me.baseLatency.Nanoseconds())/1000000),
			},
			Metadata: make(map[string]string),
		}

	case *paymentv2.FastAuthRequest:
		return &paymentv2.FastDecisionResponse{
			CorrelationId:     r.CorrelationId,
			Decision:          me.convertToV2Decision(decision),
			ReasonCode:        me.convertToV2ReasonCode(reasonCode),
			TotalTimeMicros:   uint64(me.baseLatency.Microseconds()),
			ResponseTimeNanos: uint64(time.Now().UnixNano()),
		}

	case *paymentv2.AuthRequest:
		return &paymentv2.DecisionResponse{
			CorrelationId:     r.CorrelationId,
			Decision:          me.convertToV2Decision(decision),
			ReasonCode:        me.convertToV2ReasonCode(reasonCode),
			TotalTimeMicros:   uint64(me.baseLatency.Microseconds()),
			ResponseTimeNanos: uint64(time.Now().UnixNano()),
			ProcessingStages: &paymentv2.ProcessingStages{
				RulesTimeMicros: uint32(me.baseLatency.Microseconds() * 40 / 100), // 40%
				StateTimeMicros: uint32(me.baseLatency.Microseconds() * 20 / 100), // 20%
				MlTimeMicros:    uint32(me.baseLatency.Microseconds() * 30 / 100), // 30%
				AuditTimeMicros: uint32(me.baseLatency.Microseconds() * 10 / 100), // 10%
			},
		}

	case *paymentv2.CompleteAuthRequest:
		return &paymentv2.CompleteDecisionResponse{
			CorrelationId: r.CorrelationId,
			Decision:      decision,
			ReasonCodes:   []string{reasonCode},
			Performance: &paymentv2.CompletePerformanceMetrics{
				TotalTime:   fmt.Sprintf("%.3fms", float64(me.baseLatency.Nanoseconds())/1000000),
				RulesTime:   fmt.Sprintf("%.3fms", float64(me.baseLatency.Nanoseconds()*40/100)/1000000),
				StateTime:   fmt.Sprintf("%.3fms", float64(me.baseLatency.Nanoseconds()*20/100)/1000000),
				MlTime:      fmt.Sprintf("%.3fms", float64(me.baseLatency.Nanoseconds()*30/100)/1000000),
				AuditTime:   fmt.Sprintf("%.3fms", float64(me.baseLatency.Nanoseconds()*10/100)/1000000),
			},
			Metadata: make(map[string]string),
		}

	default:
		// Unknown request type - return generic response
		return map[string]interface{}{
			"decision": decision,
			"reason_code": reasonCode,
			"timestamp": time.Now().UnixNano(),
		}
	}
}

// generateDecision creates realistic decision distribution
func (me *FastMockEngine) generateDecision() string {
	randValue := me.rng.Float64()
	
	switch {
	case randValue < me.approvalRate:
		return "APPROVE"
	case randValue < me.approvalRate + 0.10:
		return "DECLINE"
	default:
		return "REVIEW"
	}
}

// generateReasonCode creates realistic reason codes based on decision
func (me *FastMockEngine) generateReasonCode(decision string) string {
	switch decision {
	case "APPROVE":
		return "A001_APPROVED"
	case "DECLINE":
		reasons := []string{
			"R001_VELOCITY_EXCEEDED",
			"R002_AMOUNT_LIMIT",
			"R003_GEO_RESTRICTION",
			"R004_CARD_EXPIRED",
			"R005_INSUFFICIENT_FUNDS",
		}
		return reasons[me.rng.Intn(len(reasons))]
	case "REVIEW":
		reasons := []string{
			"M201_ML_HIGH_RISK",
			"M202_ML_REVIEW_QUEUE",
			"M203_UNUSUAL_PATTERN",
		}
		return reasons[me.rng.Intn(len(reasons))]
	default:
		return "S001_SYSTEM_ERROR"
	}
}

// convertToV2Decision converts string decision to V2 enum
func (me *FastMockEngine) convertToV2Decision(decision string) paymentv2.Decision {
	switch decision {
	case "APPROVE":
		return paymentv2.Decision_DECISION_APPROVE
	case "DECLINE":
		return paymentv2.Decision_DECISION_DECLINE
	case "REVIEW":
		return paymentv2.Decision_DECISION_REVIEW
	default:
		return paymentv2.Decision_DECISION_SYSTEM_ERROR
	}
}

// convertToV2ReasonCode converts string reason to V2 numeric code
func (me *FastMockEngine) convertToV2ReasonCode(reasonCode string) uint32 {
	codeMap := map[string]uint32{
		"A001_APPROVED":          1001,
		"R001_VELOCITY_EXCEEDED": 2001,
		"R002_AMOUNT_LIMIT":      2002,
		"R003_GEO_RESTRICTION":   2003,
		"R004_CARD_EXPIRED":      2004,
		"R005_INSUFFICIENT_FUNDS": 2005,
		"M201_ML_HIGH_RISK":      3201,
		"M202_ML_REVIEW_QUEUE":   3202,
		"M203_UNUSUAL_PATTERN":   3203,
		"S001_SYSTEM_ERROR":      9001,
	}
	
	if code, exists := codeMap[reasonCode]; exists {
		return code
	}
	
	return 9999 // Unknown reason code
}

// ConfigurableMockEngine allows customization of behavior for different test scenarios
type ConfigurableMockEngine struct {
	config MockEngineConfig
	rng    *rand.Rand
}

// MockEngineConfig defines configurable behavior
type MockEngineConfig struct {
	BaseLatency      time.Duration
	LatencyVariation time.Duration // Random jitter
	ErrorRate        float64
	ApprovalRate     float64
	DeclineRate      float64
	ReviewRate       float64
	
	// Stage-specific latencies for detailed testing
	RulesLatency time.Duration
	StateLatency time.Duration
	MLLatency    time.Duration
	AuditLatency time.Duration
	
	// Failure simulation
	TimeoutRate      float64
	CircuitBreakerOpen bool
}

// NewConfigurableMockEngine creates a customizable mock engine
func NewConfigurableMockEngine(config MockEngineConfig) *ConfigurableMockEngine {
	return &ConfigurableMockEngine{
		config: config,
		rng:    rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Process with configurable behavior
func (cme *ConfigurableMockEngine) Process(ctx context.Context, req interface{}) (interface{}, error) {
	// Check for circuit breaker
	if cme.config.CircuitBreakerOpen {
		return nil, errors.New("circuit_breaker_open")
	}
	
	// Simulate timeout scenarios
	if cme.rng.Float64() < cme.config.TimeoutRate {
		select {
		case <-time.After(30 * time.Second):
			return nil, errors.New("request_timeout")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	
	// Calculate total latency with jitter
	totalLatency := cme.config.BaseLatency
	if cme.config.LatencyVariation > 0 {
		jitter := time.Duration(cme.rng.Int63n(int64(cme.config.LatencyVariation)))
		totalLatency += jitter
	}
	
	// Simulate processing time
	if totalLatency > 0 {
		time.Sleep(totalLatency)
	}
	
	// Simulate errors
	if cme.rng.Float64() < cme.config.ErrorRate {
		return nil, errors.New("configurable_mock_engine_error")
	}
	
	// Update timing context if present (for M0 integration)
	if timingCtx := observ.GetProtocolTimingContext(ctx); timingCtx != nil {
		timingCtx.RecordStageLatency("rules", cme.config.RulesLatency)
		timingCtx.RecordStageLatency("state", cme.config.StateLatency)
		timingCtx.RecordStageLatency("ml", cme.config.MLLatency)
		timingCtx.RecordStageLatency("audit", cme.config.AuditLatency)
	}
	
	// Generate realistic decision
	decision := cme.generateConfigurableDecision()
	reasonCode := cme.generateReasonCode(decision)
	
	// Return appropriate response type
	return cme.generateDecisionResponse(req, decision, reasonCode, totalLatency), nil
}

// Health check with configurable failures
func (cme *ConfigurableMockEngine) Health(ctx context.Context) error {
	if cme.config.CircuitBreakerOpen {
		return errors.New("circuit_breaker_open")
	}
	
	if cme.rng.Float64() < cme.config.ErrorRate {
		return errors.New("health_check_failed")
	}
	
	return nil
}

// generateConfigurableDecision uses configured rates
func (cme *ConfigurableMockEngine) generateConfigurableDecision() string {
	randValue := cme.rng.Float64()
	
	switch {
	case randValue < cme.config.ApprovalRate:
		return "APPROVE"
	case randValue < cme.config.ApprovalRate + cme.config.DeclineRate:
		return "DECLINE"
	case randValue < cme.config.ApprovalRate + cme.config.DeclineRate + cme.config.ReviewRate:
		return "REVIEW"
	default:
		return "SYSTEM_ERROR"
	}
}

// generateDecisionResponse creates response with timing details
func (cme *ConfigurableMockEngine) generateDecisionResponse(req interface{}, decision, reasonCode string, totalLatency time.Duration) interface{} {
	switch r := req.(type) {
	case *paymentv1.AuthRequest:
		return &paymentv1.DecisionResponse{
			CorrelationId: r.CorrelationId,
			Decision:      decision,
			ReasonCodes:   []string{reasonCode},
			Performance: &paymentv1.PerformanceMetrics{
				TotalTime: fmt.Sprintf("%.3fms", float64(totalLatency.Nanoseconds())/1000000),
			},
			Metadata: make(map[string]string),
		}

	case *paymentv2.FastAuthRequest:
		return &paymentv2.FastDecisionResponse{
			CorrelationId:     r.CorrelationId,
			Decision:          cme.convertToV2Decision(decision),
			ReasonCode:        cme.convertToV2ReasonCode(reasonCode),
			TotalTimeMicros:   uint64(totalLatency.Microseconds()),
			ResponseTimeNanos: uint64(time.Now().UnixNano()),
		}

	case *paymentv2.AuthRequest:
		return &paymentv2.DecisionResponse{
			CorrelationId:     r.CorrelationId,
			Decision:          cme.convertToV2Decision(decision),
			ReasonCode:        cme.convertToV2ReasonCode(reasonCode),
			TotalTimeMicros:   uint64(totalLatency.Microseconds()),
			ResponseTimeNanos: uint64(time.Now().UnixNano()),
			ProcessingStages: &paymentv2.ProcessingStages{
				RulesTimeMicros: uint32(cme.config.RulesLatency.Microseconds()),
				StateTimeMicros: uint32(cme.config.StateLatency.Microseconds()),
				MlTimeMicros:    uint32(cme.config.MLLatency.Microseconds()),
				AuditTimeMicros: uint32(cme.config.AuditLatency.Microseconds()),
			},
		}

	default:
		return map[string]interface{}{
			"decision":    decision,
			"reason_code": reasonCode,
			"timestamp":   time.Now().UnixNano(),
			"latency_ms":  float64(totalLatency.Nanoseconds()) / 1000000,
		}
	}
}

// Helper methods for ConfigurableMockEngine
func (cme *ConfigurableMockEngine) generateReasonCode(decision string) string {
	switch decision {
	case "APPROVE":
		return "A001_APPROVED"
	case "DECLINE":
		reasons := []string{
			"R001_VELOCITY_EXCEEDED",
			"R002_AMOUNT_LIMIT",
			"R003_GEO_RESTRICTION",
		}
		return reasons[cme.rng.Intn(len(reasons))]
	case "REVIEW":
		return "M201_ML_HIGH_RISK"
	default:
		return "S001_SYSTEM_ERROR"
	}
}

func (cme *ConfigurableMockEngine) convertToV2Decision(decision string) paymentv2.Decision {
	switch decision {
	case "APPROVE":
		return paymentv2.Decision_DECISION_APPROVE
	case "DECLINE":
		return paymentv2.Decision_DECISION_DECLINE
	case "REVIEW":
		return paymentv2.Decision_DECISION_REVIEW
	default:
		return paymentv2.Decision_DECISION_SYSTEM_ERROR
	}
}

func (cme *ConfigurableMockEngine) convertToV2ReasonCode(reasonCode string) uint32 {
	codeMap := map[string]uint32{
		"A001_APPROVED":          1001,
		"R001_VELOCITY_EXCEEDED": 2001,
		"R002_AMOUNT_LIMIT":      2002,
		"R003_GEO_RESTRICTION":   2003,
		"M201_ML_HIGH_RISK":      3201,
		"S001_SYSTEM_ERROR":      9001,
	}
	
	if code, exists := codeMap[reasonCode]; exists {
		return code
	}
	
	return 9999
}