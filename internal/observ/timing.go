package observ

import (
	"context"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.uber.org/zap"
)

// StageTimer provides ultra-low-overhead timing for decision pipeline stages
type StageTimer struct {
	stages map[string]*StageMetrics
	mu     sync.RWMutex
	logger *zap.Logger
}

// StageMetrics captures performance metrics for a single stage
type StageMetrics struct {
	Name         string
	Duration     time.Duration
	Started      time.Time
	Completed    time.Time
	ErrorCount   int64
	SuccessCount int64
}

// TimingContext holds stage timing data for a single request
type TimingContext struct {
	CorrelationID string
	Stages        map[string]*StageMetrics
	TotalStarted  time.Time
	mu            sync.RWMutex
}

var (
	// Prometheus metrics for SLO monitoring
	stageLatencyHistogram = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "payment_engine_stage_duration_microseconds",
			Help:    "Duration of each decision pipeline stage in microseconds",
			Buckets: []float64{10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000, 25000, 50000}, // μs buckets
		},
		[]string{"stage", "result"},
	)
	
	totalLatencyHistogram = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "payment_engine_total_duration_microseconds", 
			Help:    "Total end-to-end decision latency in microseconds",
			Buckets: []float64{1000, 2500, 5000, 10000, 15000, 20000, 30000, 50000, 100000}, // μs buckets for total
		},
	)
	
	sloViolationCounter = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "payment_engine_slo_violations_total",
			Help: "Count of SLO violations by stage",
		},
		[]string{"stage", "threshold"},
	)
	
	stageErrorCounter = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "payment_engine_stage_errors_total",
			Help: "Count of errors by stage",
		},
		[]string{"stage", "error_type"},
	)
)

// SLO thresholds in microseconds (matching Makefile)
const (
	SLOAdapterP99 = 5000   // 5ms
	SLORulesP99   = 500    // 0.5ms  
	SLOStateP99   = 100    // 100μs
	SLOMLP99      = 3000   // 3ms
	SLOAuditP99   = 1000   // 1ms
	SLOTotalP99   = 15000  // 15ms (tighter than 30ms for safety margin)
)

// NewStageTimer creates a new performance timer
func NewStageTimer(logger *zap.Logger) *StageTimer {
	return &StageTimer{
		stages: make(map[string]*StageMetrics),
		logger: logger,
	}
}

// NewTimingContext creates a timing context for a request
func NewTimingContext(correlationID string) *TimingContext {
	return &TimingContext{
		CorrelationID: correlationID,
		Stages:        make(map[string]*StageMetrics),
		TotalStarted:  time.Now(),
	}
}

// StartStage begins timing a stage
func (tc *TimingContext) StartStage(stageName string) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	
	tc.Stages[stageName] = &StageMetrics{
		Name:    stageName,
		Started: time.Now(),
	}
}

// EndStage completes timing a stage and records metrics
func (tc *TimingContext) EndStage(stageName string, err error) {
	tc.mu.Lock()
	stage, exists := tc.Stages[stageName]
	if !exists {
		tc.mu.Unlock()
		return
	}
	
	stage.Completed = time.Now()
	stage.Duration = stage.Completed.Sub(stage.Started)
	
	if err != nil {
		stage.ErrorCount++
	} else {
		stage.SuccessCount++
	}
	tc.mu.Unlock()
	
	// Record Prometheus metrics
	durationMicros := float64(stage.Duration.Nanoseconds()) / 1000.0
	result := "success"
	if err != nil {
		result = "error"
		stageErrorCounter.WithLabelValues(stageName, err.Error()).Inc()
	}
	
	stageLatencyHistogram.WithLabelValues(stageName, result).Observe(durationMicros)
	
	// Check SLO compliance and alert if violated
	tc.checkSLOViolation(stageName, durationMicros)
}

// checkSLOViolation monitors SLO compliance and increments violation counters
func (tc *TimingContext) checkSLOViolation(stageName string, durationMicros float64) {
	var threshold float64
	var thresholdName string
	
	switch stageName {
	case "adapter_parse", "adapter_response":
		threshold = SLOAdapterP99
		thresholdName = "adapter_p99"
	case "rules_eval":
		threshold = SLORulesP99  
		thresholdName = "rules_p99"
	case "state_lookup", "state_update":
		threshold = SLOStateP99
		thresholdName = "state_p99" 
	case "ml_inference":
		threshold = SLOMLP99
		thresholdName = "ml_p99"
	case "audit_emit":
		threshold = SLOAuditP99
		thresholdName = "audit_p99"
	default:
		return
	}
	
	if durationMicros > threshold {
		sloViolationCounter.WithLabelValues(stageName, thresholdName).Inc()
	}
}

// Finish completes the timing context and records total metrics
func (tc *TimingContext) Finish() time.Duration {
	totalDuration := time.Since(tc.TotalStarted)
	totalMicros := float64(totalDuration.Nanoseconds()) / 1000.0
	
	totalLatencyHistogram.Observe(totalMicros)
	
	// Check total SLO violation
	if totalMicros > SLOTotalP99 {
		sloViolationCounter.WithLabelValues("total", "total_p99").Inc()
	}
	
	return totalDuration
}

// GetStageMetrics returns metrics for a specific stage (thread-safe)
func (tc *TimingContext) GetStageMetrics(stageName string) (*StageMetrics, bool) {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	
	stage, exists := tc.Stages[stageName]
	if !exists {
		return nil, false
	}
	
	// Return a copy to avoid race conditions
	return &StageMetrics{
		Name:         stage.Name,
		Duration:     stage.Duration,
		Started:      stage.Started,
		Completed:    stage.Completed,
		ErrorCount:   stage.ErrorCount,
		SuccessCount: stage.SuccessCount,
	}, true
}

// GetAllStageMetrics returns all stage metrics (thread-safe copy)
func (tc *TimingContext) GetAllStageMetrics() map[string]*StageMetrics {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	
	result := make(map[string]*StageMetrics, len(tc.Stages))
	for name, stage := range tc.Stages {
		result[name] = &StageMetrics{
			Name:         stage.Name,
			Duration:     stage.Duration,
			Started:      stage.Started,
			Completed:    stage.Completed,
			ErrorCount:   stage.ErrorCount,
			SuccessCount: stage.SuccessCount,
		}
	}
	return result
}

// ContextKey for storing TimingContext in context.Context
type contextKey string

const TimingContextKey contextKey = "timing_context"

// WithTimingContext adds timing context to the request context
func WithTimingContext(ctx context.Context, tc *TimingContext) context.Context {
	return context.WithValue(ctx, TimingContextKey, tc)
}

// FromContext retrieves timing context from request context
func FromContext(ctx context.Context) (*TimingContext, bool) {
	tc, ok := ctx.Value(TimingContextKey).(*TimingContext)
	return tc, ok
}

// TimedStage is a helper to automatically time a stage
func TimedStage(ctx context.Context, stageName string, fn func() error) error {
	tc, ok := FromContext(ctx)
	if !ok {
		// No timing context, execute without timing
		return fn()
	}
	
	tc.StartStage(stageName)
	err := fn()
	tc.EndStage(stageName, err)
	return err
}

// LogSLOStatus logs current SLO compliance status
func (tc *TimingContext) LogSLOStatus(logger *zap.Logger) {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	
	fields := []zap.Field{
		zap.String("correlation_id", tc.CorrelationID),
		zap.Duration("total_duration", time.Since(tc.TotalStarted)),
	}
	
	for name, stage := range tc.Stages {
		if !stage.Completed.IsZero() {
			fields = append(fields, 
				zap.Duration(name+"_duration", stage.Duration),
				zap.Int64(name+"_errors", stage.ErrorCount),
			)
		}
	}
	
	logger.Info("Request timing summary", fields...)
}