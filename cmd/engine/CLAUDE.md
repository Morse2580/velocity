# claude.md - Decision Engine Service (`/cmd/engine`)

## Component Purpose
Main decision engine service that orchestrates authorization decisions through rules, state, ML, and audit stages within **≤30ms p99 latency**.

## Architecture
```go
type DecisionEngine struct {
    rulesEngine   rules.Engine
    stateManager  state.Manager
    mlInference   ml.Inferencer
    auditLogger   audit.Logger
    tokenizer     token.Service
    metrics       observ.MetricsCollector
}

func (de *DecisionEngine) Decide(ctx context.Context, req *AuthRequest) (*DecisionResponse, error) {
    start := time.Now()
    correlationID := req.CorrelationID
    
    // Stage 1: Rules evaluation (≤0.5ms p99)
    stageStart := time.Now()
    accountState, err := de.stateManager.GetAccountState(ctx, req.PanToken)
    if err != nil {
        return de.systemError(correlationID, "S001_STATE_ERROR", err)
    }
    
    ruleResult, err := de.rulesEngine.Evaluate(ctx, req, accountState)
    de.metrics.RecordStageLatency("rules", time.Since(stageStart))
    
    if ruleResult.Decision == DECLINE {
        return de.finalizeDecision(correlationID, DECLINE, ruleResult.ReasonCode, start)
    }
    
    // Stage 2: ML inference (≤3ms p99) - only if rules allow
    if ruleResult.Decision == APPROVE {
        stageStart = time.Now()
        mlResult, err := de.mlInference.Score(ctx, req, accountState)
        de.metrics.RecordStageLatency("ml", time.Since(stageStart))
        
        if err == nil && mlResult.RiskScore > 0.8 {
            return de.finalizeDecision(correlationID, DECLINE, "M201_ML_HIGH_RISK", start)
        } else if err == nil && mlResult.RiskScore > 0.3 {
            return de.finalizeDecision(correlationID, REVIEW, "M202_ML_REVIEW_QUEUE", start)
        }
    }
    
    // Update state and finalize
    de.stateManager.UpdateAccountState(ctx, req.PanToken, req.ToTransaction())
    return de.finalizeDecision(correlationID, APPROVE, "", start)
}
```

## Service Configuration
```yaml
# /cmd/engine/config.yaml
service:
  name: "decision-engine"
  port: 8080
  metrics_port: 9090
  health_port: 8081
  
slo:
  latency_p99_ms: 30
  availability_target: 99.99
  max_concurrent_requests: 10000
  
stages:
  rules:
    timeout_ms: 1
    circuit_breaker:
      failure_threshold: 5
      reset_timeout: 30s
  
  state:
    timeout_ms: 1
    pebble_config:
      cache_size_mb: 512
      memtable_size_mb: 64
  
  ml:
    timeout_ms: 5
    circuit_breaker:
      failure_threshold: 3
      reset_timeout: 60s
    model_path: "/opt/models/fraud_model.onnx"
  
  audit:
    timeout_ms: 2
    kafka_topic: "payment-decisions"
    buffer_size: 1000
```

## Request Flow & Stages

### Stage Orchestration
```go
type StageResult struct {
    Decision    DecisionType
    ReasonCode  string
    Confidence  float64
    Duration    time.Duration
    Error       error
}

type StageExecutor interface {
    Execute(ctx context.Context, req *AuthRequest, state *AccountState) *StageResult
    Name() string
    Timeout() time.Duration
}

func (de *DecisionEngine) executeStage(ctx context.Context, executor StageExecutor, req *AuthRequest, state *AccountState) *StageResult {
    stageCtx, cancel := context.WithTimeout(ctx, executor.Timeout())
    defer cancel()
    
    start := time.Now()
    result := executor.Execute(stageCtx, req, state)
    result.Duration = time.Since(start)
    
    // Record stage metrics
    de.metrics.RecordStageLatency(executor.Name(), result.Duration)
    if result.Error != nil {
        de.metrics.IncStageErrors(executor.Name())
    }
    
    return result
}
```

### Idempotency Handling
```go
type IdempotencyCache struct {
    cache   *cache.LRU
    mutex   sync.RWMutex
    ttl     time.Duration
}

func (de *DecisionEngine) checkIdempotency(correlationID string) (*DecisionResponse, bool) {
    de.idempotencyCache.mutex.RLock()
    defer de.idempotencyCache.mutex.RUnlock()
    
    if cached, found := de.idempotencyCache.cache.Get(correlationID); found {
        response := cached.(*DecisionResponse)
        de.metrics.IncIdempotencyHits()
        return response, true
    }
    
    return nil, false
}

func (de *DecisionEngine) cacheResponse(correlationID string, response *DecisionResponse) {
    de.idempotencyCache.mutex.Lock()
    defer de.idempotencyCache.mutex.Unlock()
    
    de.idempotencyCache.cache.Add(correlationID, response)
}
```

## Error Handling & Circuit Breakers

### Fail-Open Strategy
```go
func (de *DecisionEngine) handleSystemFailure(ctx context.Context, req *AuthRequest, err error) *DecisionResponse {
    // Log the failure for investigation
    log.Error("System failure in decision engine", 
        "correlation_id", req.CorrelationID,
        "error", err,
        "fail_open", true)
    
    // Emit critical alert
    de.metrics.IncSystemFailures()
    
    // Fail-open: approve low-risk transactions, decline high-risk
    if req.AmountCents < 10000 {  // $100 threshold
        return &DecisionResponse{
            CorrelationID: req.CorrelationID,
            Decision:      APPROVE,
            ReasonCode:    "S003_FAIL_OPEN_APPROVE",
            ProcessingTimeUs: time.Since(start).Microseconds(),
        }
    }
    
    return &DecisionResponse{
        CorrelationID: req.CorrelationID,
        Decision:      DECLINE,
        ReasonCode:    "S001_SYSTEM_ERROR",
        ProcessingTimeUs: time.Since(start).Microseconds(),
    }
}
```

### Circuit Breaker Implementation
```go
type CircuitBreaker struct {
    maxFailures   int32
    resetTimeout  time.Duration
    failureCount  int32
    lastFailTime  time.Time
    state         int32  // 0=closed, 1=open, 2=half-open
}

func (cb *CircuitBreaker) Execute(fn func() error) error {
    state := atomic.LoadInt32(&cb.state)
    
    if state == 1 {  // Circuit open
        if time.Since(cb.lastFailTime) > cb.resetTimeout {
            atomic.StoreInt32(&cb.state, 2)  // Half-open
        } else {
            return ErrCircuitOpen
        }
    }
    
    err := fn()
    
    if err != nil {
        cb.recordFailure()
    } else if state == 2 {  // Half-open success
        cb.reset()
    }
    
    return err
}
```

## Health Checks & Observability

### Health Check Endpoints
```go
func (de *DecisionEngine) setupHealthChecks() {
    http.HandleFunc("/health", de.healthCheck)
    http.HandleFunc("/health/deep", de.deepHealthCheck)
    http.HandleFunc("/ready", de.readinessCheck)
    http.HandleFunc("/metrics", promhttp.Handler())
}

func (de *DecisionEngine) healthCheck(w http.ResponseWriter, r *http.Request) {
    status := HealthStatus{
        Service:   "decision-engine",
        Status:    "healthy",
        Timestamp: time.Now().UTC(),
        Version:   version.BuildInfo(),
    }
    
    // Quick checks only (< 10ms total)
    checks := []func() error{
        de.rulesEngine.HealthCheck,
        de.stateManager.HealthCheck,  
        de.auditLogger.HealthCheck,
    }
    
    for _, check := range checks {
        if err := check(); err != nil {
            status.Status = "unhealthy"
            status.Error = err.Error()
            w.WriteHeader(http.StatusServiceUnavailable)
            break
        }
    }
    
    json.NewEncoder(w).Encode(status)
}
```

### Metrics Collection
```go
func (de *DecisionEngine) recordMetrics(response *DecisionResponse, stageMetrics map[string]time.Duration) {
    // Business metrics
    DecisionCounter.WithLabelValues(
        response.Decision.String(),
        response.ReasonCode,
        "engine",
    ).Inc()
    
    // Technical metrics
    RequestDuration.Observe(float64(response.ProcessingTimeUs) / 1000000.0)
    
    // Stage-level metrics
    for stage, duration := range stageMetrics {
        StageLatency.WithLabelValues(stage).Observe(duration.Seconds())
    }
}
```

## Startup & Shutdown

### Service Initialization
```go
func main() {
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()
    
    // Load configuration
    config, err := loadConfig()
    if err != nil {
        log.Fatal("Failed to load config", err)
    }
    
    // Initialize dependencies
    engine, err := initializeDecisionEngine(ctx, config)
    if err != nil {
        log.Fatal("Failed to initialize decision engine", err)
    }
    
    // Setup signal handling for graceful shutdown
    sigChan := make(chan os.Signal, 1)
    signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
    
    // Start HTTP server
    server := &http.Server{
        Addr:    fmt.Sprintf(":%d", config.Service.Port),
        Handler: engine.Handler(),
    }
    
    go func() {
        if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Fatal("HTTP server failed", err)
        }
    }()
    
    log.Info("Decision engine started", "port", config.Service.Port)
    
    // Wait for shutdown signal
    <-sigChan
    log.Info("Shutdown signal received")
    
    // Graceful shutdown with timeout
    shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer shutdownCancel()
    
    if err := engine.Shutdown(shutdownCtx); err != nil {
        log.Error("Graceful shutdown failed", err)
    }
    
    log.Info("Decision engine shut down")
}
```

### Graceful Shutdown
```go
func (de *DecisionEngine) Shutdown(ctx context.Context) error {
    log.Info("Starting graceful shutdown")
    
    // Stop accepting new requests
    de.server.SetKeepAlivesEnabled(false)
    
    // Drain existing requests
    if err := de.server.Shutdown(ctx); err != nil {
        return fmt.Errorf("server shutdown failed: %w", err)
    }
    
    // Close dependencies
    if err := de.stateManager.Close(); err != nil {
        log.Error("State manager close failed", err)
    }
    
    if err := de.auditLogger.Close(); err != nil {
        log.Error("Audit logger close failed", err)
    }
    
    log.Info("Graceful shutdown completed")
    return nil
}
```