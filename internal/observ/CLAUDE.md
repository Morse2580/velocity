# claude.md - Metrics & Observability (`/internal/observ`)

## Component Purpose
Comprehensive observability instrumentation providing metrics, tracing, and structured logging to ensure SLO compliance and operational visibility.

## Architecture
```go
type MetricsCollector interface {
    RecordDecision(decision DecisionType, reasonCode string, processingTimeUs int64)
    RecordStageLatency(stage string, duration time.Duration)
    IncComponentFailures(component string)
    IncIdempotencyHits()
    SetDegradedMode(enabled bool)
    GetHealthStatus() *HealthStatus
}

type ObservabilityManager struct {
    prometheusRegistry *prometheus.Registry
    tracerProvider     trace.TracerProvider
    logger            *slog.Logger
    healthCollector   *HealthCollector
    metricsServer     *http.Server
}
```

## Prometheus Metrics

### Business Metrics
```go
var (
    // Decision outcomes
    DecisionCounter = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "engine_decisions_total",
            Help: "Total number of decisions made by type and reason",
        },
        []string{"decision", "reason_code", "channel"},
    )
    
    // Revenue impact tracking
    ApprovedAmountCounter = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "engine_approved_amount_cents_total",
            Help: "Total approved transaction amount in cents",
        },
        []string{"currency", "channel"},
    )
    
    // Fraud prevention estimates
    DeclinedAmountCounter = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "engine_declined_amount_cents_total", 
            Help: "Total declined transaction amount in cents (potential fraud prevented)",
        },
        []string{"reason_code", "channel"},
    )
)
```

### Technical Performance Metrics
```go
var (
    // Request latency (main SLO metric)
    RequestDuration = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "engine_request_duration_seconds",
            Help:    "Request processing time in seconds",
            Buckets: []float64{0.001, 0.005, 0.010, 0.015, 0.020, 0.025, 0.030, 0.050, 0.100},
        },
        []string{"channel"},
    )
    
    // Stage-level latency breakdown
    StageLatency = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "engine_stage_duration_seconds",
            Help:    "Processing time per decision stage",
            Buckets: []float64{0.0001, 0.0005, 0.001, 0.002, 0.005, 0.010, 0.020},
        },
        []string{"stage"},
    )
    
    // System health indicators
    ComponentFailures = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "engine_component_failures_total",
            Help: "Number of component failures by type",
        },
        []string{"component", "error_type"},
    )
    
    // Idempotency cache metrics
    IdempotencyHits = prometheus.NewCounter(
        prometheus.CounterOpts{
            Name: "engine_idempotency_hits_total",
            Help: "Number of duplicate requests served from cache",
        },
    )
    
    IdempotencyCacheSize = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "engine_idempotency_cache_entries",
            Help: "Current number of entries in idempotency cache",
        },
    )
    
    // Degraded mode indicator
    DegradedMode = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "engine_degraded_mode",
            Help: "Whether engine is running in degraded mode (1=degraded, 0=normal)",
        },
        []string{"failed_component"},
    )
)
```

### Component-Specific Metrics
```go
// Pebble/State metrics
var (
    PebbleOperationDuration = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "pebble_operation_duration_seconds",
            Help:    "Pebble database operation latency",
            Buckets: []float64{0.00001, 0.00005, 0.0001, 0.0005, 0.001, 0.005, 0.010},
        },
        []string{"operation"},
    )
    
    PebbleCompactionDuration = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "pebble_compaction_duration_seconds", 
            Help:    "Time spent in Pebble compaction",
            Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30, 60},
        },
    )
    
    PebbleCacheHitRate = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "pebble_cache_hit_rate",
            Help: "Pebble cache hit rate (0.0-1.0)",
        },
    )
)

// ML inference metrics
var (
    MLInferenceLatency = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "ml_inference_duration_seconds",
            Help:    "ML model inference latency",
            Buckets: []float64{0.0005, 0.001, 0.002, 0.003, 0.005, 0.010, 0.020},
        },
    )
    
    MLRiskScoreDistribution = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "ml_risk_score",
            Help:    "Distribution of ML risk scores",
            Buckets: []float64{0.0, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1.0},
        },
    )
    
    MLCircuitBreakerState = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "ml_circuit_breaker_state",
            Help: "ML circuit breaker state (0=closed, 1=open, 2=half-open)",
        },
    )
)

// Audit system metrics
var (
    AuditEmissionLatency = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "audit_emission_duration_seconds",
            Help:    "Time to emit audit events to Kafka",
            Buckets: []float64{0.0001, 0.0005, 0.001, 0.002, 0.005, 0.010, 0.020},
        },
    )
    
    AuditHashChainLength = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "audit_hash_chain_length",
            Help: "Current length of audit hash chain",
        },
    )
    
    AuditKafkaProducerErrors = prometheus.NewCounter(
        prometheus.CounterOpts{
            Name: "audit_kafka_producer_errors_total",
            Help: "Number of Kafka producer errors",
        },
    )
)
```

## OpenTelemetry Tracing

### Trace Instrumentation
```go
func (mc *MetricsCollector) InstrumentDecision(ctx context.Context, req *AuthRequest) (context.Context, trace.Span) {
    tracer := otel.Tracer("payment-decision-engine")
    
    ctx, span := tracer.Start(ctx, "engine.decide",
        trace.WithAttributes(
            attribute.String("correlation_id", req.CorrelationID),
            attribute.String("channel", req.Channel),
            attribute.Int64("amount_cents", req.AmountCents),
            attribute.String("currency", req.CurrencyCode),
            attribute.String("merchant_id", req.MerchantID),
            attribute.String("mcc", req.MCC),
            // Never trace PAN token or other sensitive data
        ),
    )
    
    return ctx, span
}

func (mc *MetricsCollector) InstrumentStage(ctx context.Context, stageName string) (context.Context, trace.Span) {
    tracer := otel.Tracer("payment-decision-engine")
    
    return tracer.Start(ctx, fmt.Sprintf("engine.%s", stageName),
        trace.WithAttributes(
            attribute.String("stage", stageName),
        ),
    )
}
```

### Span Enrichment
```go
func (mc *MetricsCollector) EnrichSpanWithResult(span trace.Span, decision DecisionType, reasonCode string, processingTime time.Duration) {
    span.SetAttributes(
        attribute.String("decision", decision.String()),
        attribute.String("reason_code", reasonCode),
        attribute.Int64("processing_time_us", processingTime.Microseconds()),
    )
    
    // Set span status based on decision
    if decision == DECLINE && strings.HasPrefix(reasonCode, "S") {
        span.SetStatus(codes.Error, reasonCode)
    } else {
        span.SetStatus(codes.Ok, "")
    }
}
```

## Structured Logging

### Log Configuration
```go
func NewStructuredLogger(config *LoggingConfig) *slog.Logger {
    var handler slog.Handler
    
    switch config.Format {
    case "json":
        handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
            Level: parseLogLevel(config.Level),
            ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
                // Redact sensitive fields
                return redactSensitiveData(a)
            },
        })
    case "text":
        handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
            Level: parseLogLevel(config.Level),
        })
    }
    
    return slog.New(handler)
}
```

### Decision Logging
```go
type DecisionLogEntry struct {
    CorrelationID    string                 `json:"correlation_id"`
    Decision         string                 `json:"decision"`
    ReasonCode       string                 `json:"reason_code,omitempty"`
    ProcessingTimeUs int64                  `json:"processing_time_us"`
    StageMetrics     map[string]int64       `json:"stage_metrics,omitempty"`
    Channel          string                 `json:"channel"`
    AmountCents      int64                  `json:"amount_cents"`
    CurrencyCode     string                 `json:"currency_code"`
    MerchantID       string                 `json:"merchant_id"`
    MCC              string                 `json:"mcc,omitempty"`
    // NOTE: Never log PAN tokens or other sensitive data
}

func (mc *MetricsCollector) LogDecision(req *AuthRequest, response *DecisionResponse, stageMetrics map[string]time.Duration) {
    entry := DecisionLogEntry{
        CorrelationID:    response.CorrelationID,
        Decision:         response.Decision.String(),
        ReasonCode:       response.ReasonCode,
        ProcessingTimeUs: response.ProcessingTimeUs,
        StageMetrics:     convertToMicroseconds(stageMetrics),
        Channel:          req.Channel,
        AmountCents:      req.AmountCents,
        CurrencyCode:     req.CurrencyCode,
        MerchantID:       req.MerchantID,
        MCC:              req.MCC,
    }
    
    mc.logger.Info("Decision completed",
        slog.Any("decision", entry),
        slog.String("level", "business"),
    )
}
```

### Sensitive Data Redaction
```go
func redactSensitiveData(attr slog.Attr) slog.Attr {
    sensitiveFields := map[string]bool{
        "pan":         true,
        "pan_token":   true,
        "cvv":         true,
        "pin":         true,
        "auth_code":   true,
    }
    
    if sensitiveFields[attr.Key] {
        return slog.Attr{
            Key:   attr.Key,
            Value: slog.StringValue("[REDACTED]"),
        }
    }
    
    return attr
}
```

## Health Checks & Status

### Health Check Implementation
```go
type HealthCollector struct {
    components map[string]HealthChecker
    overall    HealthStatus
    mutex      sync.RWMutex
}

type HealthChecker interface {
    HealthCheck() error
    Name() string
}

type HealthStatus struct {
    Status     string                 `json:"status"`
    Components map[string]ComponentHealth `json:"components"`
    Timestamp  time.Time              `json:"timestamp"`
    Uptime     time.Duration          `json:"uptime"`
}

type ComponentHealth struct {
    Status    string        `json:"status"`
    Latency   time.Duration `json:"latency,omitempty"`
    Error     string        `json:"error,omitempty"`
    LastCheck time.Time     `json:"last_check"`
}

func (hc *HealthCollector) OverallHealth() *HealthStatus {
    hc.mutex.RLock()
    defer hc.mutex.RUnlock()
    
    status := &HealthStatus{
        Status:     "healthy",
        Components: make(map[string]ComponentHealth),
        Timestamp:  time.Now().UTC(),
        Uptime:     time.Since(startTime),
    }
    
    // Check all components
    for name, checker := range hc.components {
        start := time.Now()
        err := checker.HealthCheck()
        latency := time.Since(start)
        
        componentHealth := ComponentHealth{
            Latency:   latency,
            LastCheck: time.Now().UTC(),
        }
        
        if err != nil {
            componentHealth.Status = "unhealthy"
            componentHealth.Error = err.Error()
            status.Status = "degraded"  // Overall status degraded
        } else {
            componentHealth.Status = "healthy"
        }
        
        status.Components[name] = componentHealth
    }
    
    return status
}
```

### Deep Health Checks
```go
func (hc *HealthCollector) DeepHealthCheck(ctx context.Context) *HealthStatus {
    ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()
    
    status := hc.OverallHealth()
    
    // Additional deep checks
    deepChecks := []struct {
        name string
        fn   func(context.Context) error
    }{
        {"slo_compliance", hc.checkSLOCompliance},
        {"resource_usage", hc.checkResourceUsage},
        {"external_dependencies", hc.checkExternalDeps},
    }
    
    for _, check := range deepChecks {
        start := time.Now()
        err := check.fn(ctx)
        latency := time.Since(start)
        
        componentHealth := ComponentHealth{
            Latency:   latency,
            LastCheck: time.Now().UTC(),
        }
        
        if err != nil {
            componentHealth.Status = "warning"
            componentHealth.Error = err.Error()
        } else {
            componentHealth.Status = "healthy"
        }
        
        status.Components[check.name] = componentHealth
    }
    
    return status
}
```

## SLO Monitoring

### SLO Compliance Tracking
```go
func (mc *MetricsCollector) checkSLOCompliance(ctx context.Context) error {
    // Query Prometheus for recent p99 latency
    query := `histogram_quantile(0.99, engine_request_duration_seconds)`
    
    result, err := mc.prometheusClient.Query(ctx, query, time.Now())
    if err != nil {
        return fmt.Errorf("failed to query latency metrics: %w", err)
    }
    
    if len(result.(model.Vector)) == 0 {
        return errors.New("no latency data available")
    }
    
    p99Latency := float64(result.(model.Vector)[0].Value)
    
    // Check against SLO threshold (30ms = 0.030 seconds)
    if p99Latency > 0.030 {
        return fmt.Errorf("p99 latency %.3fs exceeds 30ms SLO", p99Latency)
    }
    
    return nil
}
```

### Error Budget Tracking
```go
type ErrorBudgetTracker struct {
    totalRequests     float64
    errorRequests     float64
    availabilityTarget float64  // 99.99% = 0.9999
    measurementWindow time.Duration
}

func (ebt *ErrorBudgetTracker) GetErrorBudgetStatus() *ErrorBudgetStatus {
    errorRate := ebt.errorRequests / ebt.totalRequests
    availabilityActual := 1.0 - errorRate
    
    budgetUsed := (ebt.availabilityTarget - availabilityActual) / (1.0 - ebt.availabilityTarget)
    budgetRemaining := 1.0 - budgetUsed
    
    return &ErrorBudgetStatus{
        BudgetUsed:         budgetUsed,
        BudgetRemaining:    budgetRemaining,
        ActualAvailability: availabilityActual,
        TargetAvailability: ebt.availabilityTarget,
        ErrorRate:          errorRate,
    }
}
```

## Metrics Server & Endpoints

### HTTP Metrics Server
```go
func (om *ObservabilityManager) StartMetricsServer(port int) error {
    mux := http.NewServeMux()
    
    // Prometheus metrics endpoint
    mux.Handle("/metrics", promhttp.Handler())
    
    // Health check endpoints
    mux.HandleFunc("/health", om.healthCheckHandler)
    mux.HandleFunc("/health/deep", om.deepHealthCheckHandler)
    
    // SLO status endpoint
    mux.HandleFunc("/slo/status", om.sloStatusHandler)
    
    server := &http.Server{
        Addr:    fmt.Sprintf(":%d", port),
        Handler: mux,
    }
    
    om.metricsServer = server
    
    go func() {
        if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Error("Metrics server failed", "error", err)
        }
    }()
    
    return nil
}
```

### Custom Metrics Endpoints
```go
func (om *ObservabilityManager) sloStatusHandler(w http.ResponseWriter, r *http.Request) {
    status := om.healthCollector.checkSLOCompliance(r.Context())
    
    w.Header().Set("Content-Type", "application/json")
    if status != nil {
        w.WriteHeader(http.StatusServiceUnavailable)
    } else {
        w.WriteHeader(http.StatusOK)
    }
    
    response := map[string]interface{}{
        "slo_compliant": status == nil,
        "timestamp":    time.Now().UTC(),
    }
    
    if status != nil {
        response["error"] = status.Error()
    }
    
    json.NewEncoder(w).Encode(response)
}
```