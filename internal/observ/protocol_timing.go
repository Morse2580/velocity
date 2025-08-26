package observ

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.uber.org/zap"
)

// Protocol-specific timing extensions for M0 timing framework
// Measures parsing, serialization, and routing performance

var (
	// Protocol parsing metrics
	protocolParseLatencyHistogram = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "payment_engine_protocol_parse_duration_microseconds",
			Help:    "Protocol parsing duration in microseconds by version and type",
			Buckets: []float64{10, 25, 50, 100, 200, 300, 500, 1000, 2000, 5000}, // μs buckets optimized for parsing
		},
		[]string{"protocol_version", "message_type", "deployment_profile"},
	)
	
	protocolSerializeLatencyHistogram = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "payment_engine_protocol_serialize_duration_microseconds", 
			Help:    "Protocol serialization duration in microseconds by version and type",
			Buckets: []float64{10, 25, 50, 100, 200, 300, 500, 1000, 2000, 5000},
		},
		[]string{"protocol_version", "message_type", "deployment_profile"},
	)
	
	protocolSizeHistogram = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "payment_engine_protocol_message_size_bytes",
			Help:    "Protocol message size in bytes by version and type",
			Buckets: []float64{50, 100, 200, 500, 1000, 2000, 5000, 10000}, // byte buckets
		},
		[]string{"protocol_version", "message_type", "deployment_profile"},
	)
	
	protocolRoutingLatencyHistogram = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "payment_engine_protocol_routing_duration_microseconds",
			Help:    "Protocol routing decision duration in microseconds",
			Buckets: []float64{1, 5, 10, 25, 50, 100, 200, 500}, // Very low latency buckets for routing
		},
		[]string{"source_endpoint", "target_endpoint", "classification_reason"},
	)
	
	// SLO compliance metrics for protocol parsing
	protocolSLOViolationCounter = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "payment_engine_protocol_slo_violations_total",
			Help: "Count of protocol SLO violations by type and threshold",
		},
		[]string{"protocol_version", "slo_type", "threshold_name", "deployment_profile"},
	)
	
	// Performance improvement tracking
	protocolImprovementGauge = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "payment_engine_protocol_improvement_ratio",
			Help: "Performance improvement ratio (optimized/traditional)",
		},
		[]string{"metric_type", "deployment_profile"},
	)
)

// Protocol SLO thresholds (microseconds) - aligned with router.go
const (
	SLOProtocolFastParse     = 300  // 300μs for fast parsing
	SLOProtocolStandardParse = 500  // 500μs for standard parsing
	SLOProtocolCompleteParse = 2000 // 2ms for complete parsing (traditional)
	SLOProtocolRouting       = 50   // 50μs for routing decisions
)

// ProtocolTimingContext extends TimingContext with protocol-specific measurements
type ProtocolTimingContext struct {
	*TimingContext
	protocolMetrics *ProtocolMetrics
	mu              sync.RWMutex
}

// ProtocolMetrics tracks protocol-specific performance data
type ProtocolMetrics struct {
	ParseDuration      time.Duration
	SerializeDuration  time.Duration
	RoutingDuration    time.Duration
	MessageSizeBytes   int
	ProtocolVersion    string
	MessageType        string
	DeploymentProfile  string
	EndpointType       string
	ClassificationTime time.Duration
	ConversionTime     time.Duration
	
	// Performance comparison data
	BaselineParseTime time.Duration // For improvement ratio calculation
	ImprovementRatio  float64
}

// NewProtocolTimingContext creates a timing context with protocol extensions
func NewProtocolTimingContext(correlationID string, profile string) *ProtocolTimingContext {
	return &ProtocolTimingContext{
		TimingContext:   NewTimingContext(correlationID),
		protocolMetrics: &ProtocolMetrics{
			DeploymentProfile: profile,
		},
	}
}

// StartProtocolParsing begins timing protocol parsing
func (ptc *ProtocolTimingContext) StartProtocolParsing(version, messageType string) {
	ptc.mu.Lock()
	defer ptc.mu.Unlock()
	
	ptc.protocolMetrics.ProtocolVersion = version
	ptc.protocolMetrics.MessageType = messageType
	
	stageName := fmt.Sprintf("protocol_parse_%s_%s", version, messageType)
	ptc.StartStage(stageName)
}

// EndProtocolParsing completes timing protocol parsing and records metrics
func (ptc *ProtocolTimingContext) EndProtocolParsing(err error, messageSize int) {
	ptc.mu.Lock()
	defer ptc.mu.Unlock()
	
	stageName := fmt.Sprintf("protocol_parse_%s_%s", 
		ptc.protocolMetrics.ProtocolVersion, 
		ptc.protocolMetrics.MessageType)
	
	ptc.EndStage(stageName, err)
	
	// Get the stage metrics
	if stage, exists := ptc.GetStageMetrics(stageName); exists {
		ptc.protocolMetrics.ParseDuration = stage.Duration
		ptc.protocolMetrics.MessageSizeBytes = messageSize
		
		// Record Prometheus metrics
		durationMicros := float64(stage.Duration.Nanoseconds()) / 1000.0
		result := "success"
		if err != nil {
			result = "error"
		}
		
		protocolParseLatencyHistogram.WithLabelValues(
			ptc.protocolMetrics.ProtocolVersion,
			ptc.protocolMetrics.MessageType,
			ptc.protocolMetrics.DeploymentProfile,
		).Observe(durationMicros)
		
		protocolSizeHistogram.WithLabelValues(
			ptc.protocolMetrics.ProtocolVersion,
			ptc.protocolMetrics.MessageType,
			ptc.protocolMetrics.DeploymentProfile,
		).Observe(float64(messageSize))
		
		// Check SLO compliance
		ptc.checkProtocolSLOCompliance(stageName, durationMicros)
	}
}

// StartProtocolSerialization begins timing protocol serialization
func (ptc *ProtocolTimingContext) StartProtocolSerialization(version, messageType string) {
	ptc.mu.Lock()
	defer ptc.mu.Unlock()
	
	stageName := fmt.Sprintf("protocol_serialize_%s_%s", version, messageType)
	ptc.StartStage(stageName)
}

// EndProtocolSerialization completes timing protocol serialization
func (ptc *ProtocolTimingContext) EndProtocolSerialization(err error, messageSize int) {
	ptc.mu.Lock()
	defer ptc.mu.Unlock()
	
	stageName := fmt.Sprintf("protocol_serialize_%s_%s",
		ptc.protocolMetrics.ProtocolVersion,
		ptc.protocolMetrics.MessageType)
		
	ptc.EndStage(stageName, err)
	
	if stage, exists := ptc.GetStageMetrics(stageName); exists {
		ptc.protocolMetrics.SerializeDuration = stage.Duration
		
		durationMicros := float64(stage.Duration.Nanoseconds()) / 1000.0
		
		protocolSerializeLatencyHistogram.WithLabelValues(
			ptc.protocolMetrics.ProtocolVersion,
			ptc.protocolMetrics.MessageType,
			ptc.protocolMetrics.DeploymentProfile,
		).Observe(durationMicros)
	}
}

// StartProtocolRouting begins timing protocol routing decisions
func (ptc *ProtocolTimingContext) StartProtocolRouting(sourceEndpoint string) {
	ptc.mu.Lock()
	defer ptc.mu.Unlock()
	
	ptc.protocolMetrics.EndpointType = sourceEndpoint
	ptc.StartStage("protocol_routing")
}

// EndProtocolRouting completes timing protocol routing
func (ptc *ProtocolTimingContext) EndProtocolRouting(err error, targetEndpoint, reason string) {
	ptc.mu.Lock()
	defer ptc.mu.Unlock()
	
	ptc.EndStage("protocol_routing", err)
	
	if stage, exists := ptc.GetStageMetrics("protocol_routing"); exists {
		ptc.protocolMetrics.RoutingDuration = stage.Duration
		
		durationMicros := float64(stage.Duration.Nanoseconds()) / 1000.0
		
		protocolRoutingLatencyHistogram.WithLabelValues(
			ptc.protocolMetrics.EndpointType,
			targetEndpoint,
			reason,
		).Observe(durationMicros)
		
		// Check routing SLO (very strict - 50μs)
		if durationMicros > SLOProtocolRouting {
			protocolSLOViolationCounter.WithLabelValues(
				"routing",
				"slo_routing",
				"routing_p99_50us",
				ptc.protocolMetrics.DeploymentProfile,
			).Inc()
		}
	}
}

// RecordProtocolImprovement records performance improvement metrics
func (ptc *ProtocolTimingContext) RecordProtocolImprovement(metricType string, baselineTime, optimizedTime time.Duration) {
	ptc.mu.Lock()
	defer ptc.mu.Unlock()
	
	if baselineTime > 0 && optimizedTime > 0 {
		ratio := float64(optimizedTime) / float64(baselineTime)
		improvementPercent := (1.0 - ratio) * 100.0
		
		ptc.protocolMetrics.BaselineParseTime = baselineTime
		ptc.protocolMetrics.ImprovementRatio = ratio
		
		protocolImprovementGauge.WithLabelValues(
			metricType,
			ptc.protocolMetrics.DeploymentProfile,
		).Set(ratio)
		
		// Log significant improvements
		if improvementPercent >= 50.0 {
			// This would be logged by the caller with proper logger
			_ = improvementPercent // Use the value to prevent unused variable warning
		}
	}
}

// checkProtocolSLOCompliance monitors protocol SLO compliance
func (ptc *ProtocolTimingContext) checkProtocolSLOCompliance(stageName string, durationMicros float64) {
	var threshold float64
	var thresholdName string
	
	// Determine appropriate threshold based on protocol version and type
	switch {
	case ptc.protocolMetrics.ProtocolVersion == "v2" && ptc.protocolMetrics.MessageType == "FastAuthRequest":
		threshold = SLOProtocolFastParse
		thresholdName = "fast_parse_300us"
		
	case ptc.protocolMetrics.ProtocolVersion == "v2" && ptc.protocolMetrics.MessageType == "AuthRequest":
		threshold = SLOProtocolStandardParse
		thresholdName = "standard_parse_500us"
		
	case ptc.protocolMetrics.ProtocolVersion == "v1":
		threshold = SLOProtocolCompleteParse
		thresholdName = "complete_parse_2000us"
		
	default:
		return // No SLO defined for this combination
	}
	
	if durationMicros > threshold {
		protocolSLOViolationCounter.WithLabelValues(
			ptc.protocolMetrics.ProtocolVersion,
			"parse_latency",
			thresholdName,
			ptc.protocolMetrics.DeploymentProfile,
		).Inc()
	}
}

// GetProtocolMetrics returns protocol-specific metrics (thread-safe)
func (ptc *ProtocolTimingContext) GetProtocolMetrics() *ProtocolMetrics {
	ptc.mu.RLock()
	defer ptc.mu.RUnlock()
	
	// Return a copy to prevent race conditions
	return &ProtocolMetrics{
		ParseDuration:      ptc.protocolMetrics.ParseDuration,
		SerializeDuration:  ptc.protocolMetrics.SerializeDuration,
		RoutingDuration:    ptc.protocolMetrics.RoutingDuration,
		MessageSizeBytes:   ptc.protocolMetrics.MessageSizeBytes,
		ProtocolVersion:    ptc.protocolMetrics.ProtocolVersion,
		MessageType:        ptc.protocolMetrics.MessageType,
		DeploymentProfile:  ptc.protocolMetrics.DeploymentProfile,
		EndpointType:       ptc.protocolMetrics.EndpointType,
		ClassificationTime: ptc.protocolMetrics.ClassificationTime,
		ConversionTime:     ptc.protocolMetrics.ConversionTime,
		BaselineParseTime:  ptc.protocolMetrics.BaselineParseTime,
		ImprovementRatio:   ptc.protocolMetrics.ImprovementRatio,
	}
}

// LogProtocolPerformance logs comprehensive protocol performance metrics
func (ptc *ProtocolTimingContext) LogProtocolPerformance(logger *zap.Logger) {
	ptc.mu.RLock()
	defer ptc.mu.RUnlock()
	
	metrics := ptc.protocolMetrics
	
	fields := []zap.Field{
		zap.String("correlation_id", ptc.CorrelationID),
		zap.String("protocol_version", metrics.ProtocolVersion),
		zap.String("message_type", metrics.MessageType),
		zap.String("deployment_profile", metrics.DeploymentProfile),
		zap.Duration("parse_duration", metrics.ParseDuration),
		zap.Duration("serialize_duration", metrics.SerializeDuration),
		zap.Duration("routing_duration", metrics.RoutingDuration),
		zap.Int("message_size_bytes", metrics.MessageSizeBytes),
	}
	
	if metrics.BaselineParseTime > 0 {
		improvementPercent := (1.0 - metrics.ImprovementRatio) * 100.0
		fields = append(fields,
			zap.Duration("baseline_parse_time", metrics.BaselineParseTime),
			zap.Float64("improvement_ratio", metrics.ImprovementRatio),
			zap.Float64("improvement_percent", improvementPercent),
		)
	}
	
	// Include total timing from base TimingContext
	totalDuration := time.Since(ptc.TotalStarted)
	fields = append(fields, zap.Duration("total_duration", totalDuration))
	
	logger.Info("Protocol performance summary", fields...)
}

// Context helpers for protocol timing

type protocolTimingContextKey string

const ProtocolTimingContextKey protocolTimingContextKey = "protocol_timing_context"

// WithProtocolTimingContext adds protocol timing context to the request context
func WithProtocolTimingContext(ctx context.Context, ptc *ProtocolTimingContext) context.Context {
	return context.WithValue(ctx, ProtocolTimingContextKey, ptc)
}

// FromProtocolContext retrieves protocol timing context from request context
func FromProtocolContext(ctx context.Context) (*ProtocolTimingContext, bool) {
	ptc, ok := ctx.Value(ProtocolTimingContextKey).(*ProtocolTimingContext)
	return ptc, ok
}

// TimedProtocolOperation is a helper to automatically time protocol operations
func TimedProtocolOperation(
	ctx context.Context,
	operationType string,
	protocolVersion string,
	messageType string,
	fn func() (interface{}, int, error), // returns result, size, error
) (interface{}, error) {
	
	ptc, ok := FromProtocolContext(ctx)
	if !ok {
		// No protocol timing context, execute without timing
		result, _, err := fn()
		return result, err
	}
	
	switch operationType {
	case "parse":
		ptc.StartProtocolParsing(protocolVersion, messageType)
		result, size, err := fn()
		ptc.EndProtocolParsing(err, size)
		return result, err
		
	case "serialize":
		ptc.StartProtocolSerialization(protocolVersion, messageType)
		result, size, err := fn()
		ptc.EndProtocolSerialization(err, size)
		return result, err
		
	default:
		// Unknown operation type, execute without specific timing
		result, _, err := fn()
		return result, err
	}
}

// Protocol performance comparison utilities

// CompareProtocolVersions measures and compares performance between protocol versions
func CompareProtocolVersions(
	ctx context.Context,
	logger *zap.Logger,
	v1ParseFunc func() (interface{}, int, error),
	v2ParseFunc func() (interface{}, int, error),
	profile string,
) *ProtocolComparisonResult {
	
	result := &ProtocolComparisonResult{
		DeploymentProfile: profile,
	}
	
	// Measure V1 performance
	ptcV1 := NewProtocolTimingContext("comparison_v1", profile)
	ctxV1 := WithProtocolTimingContext(ctx, ptcV1)
	
	_, v1Err := TimedProtocolOperation(ctxV1, "parse", "v1", "AuthRequest", v1ParseFunc)
	if v1Err == nil {
		v1Metrics := ptcV1.GetProtocolMetrics()
		result.V1ParseTime = v1Metrics.ParseDuration
		result.V1MessageSize = v1Metrics.MessageSizeBytes
	}
	
	// Measure V2 performance
	ptcV2 := NewProtocolTimingContext("comparison_v2", profile)
	ctxV2 := WithProtocolTimingContext(ctx, ptcV2)
	
	_, v2Err := TimedProtocolOperation(ctxV2, "parse", "v2", "FastAuthRequest", v2ParseFunc)
	if v2Err == nil {
		v2Metrics := ptcV2.GetProtocolMetrics()
		result.V2ParseTime = v2Metrics.ParseDuration
		result.V2MessageSize = v2Metrics.MessageSizeBytes
	}
	
	// Calculate improvement
	if result.V1ParseTime > 0 && result.V2ParseTime > 0 {
		result.Improvement = result.V1ParseTime - result.V2ParseTime
		result.ImprovementPercent = float64(result.Improvement) / float64(result.V1ParseTime) * 100.0
		result.ImprovementRatio = float64(result.V2ParseTime) / float64(result.V1ParseTime)
		
		// Record improvement metrics
		ptcV2.RecordProtocolImprovement("parse_latency", result.V1ParseTime, result.V2ParseTime)
	}
	
	// Log comparison results
	logger.Info("Protocol version comparison completed",
		zap.String("deployment_profile", profile),
		zap.Duration("v1_parse_time", result.V1ParseTime),
		zap.Duration("v2_parse_time", result.V2ParseTime),
		zap.Duration("improvement", result.Improvement),
		zap.Float64("improvement_percent", result.ImprovementPercent),
		zap.Int("v1_message_size", result.V1MessageSize),
		zap.Int("v2_message_size", result.V2MessageSize),
	)
	
	return result
}

// ProtocolComparisonResult holds comparison data between protocol versions
type ProtocolComparisonResult struct {
	DeploymentProfile   string
	V1ParseTime         time.Duration
	V2ParseTime         time.Duration
	V1MessageSize       int
	V2MessageSize       int
	Improvement         time.Duration
	ImprovementPercent  float64
	ImprovementRatio    float64
	MeetsRequirement    bool // >2ms improvement requirement
}

// ValidateImprovementRequirement checks if the improvement meets the >2ms requirement
func (pcr *ProtocolComparisonResult) ValidateImprovementRequirement() bool {
	pcr.MeetsRequirement = pcr.Improvement >= 2*time.Millisecond
	return pcr.MeetsRequirement
}