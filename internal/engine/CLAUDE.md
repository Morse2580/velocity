# claude.md - Core Decision Pipeline (`/internal/engine`)

## Component Purpose
Core orchestration engine that coordinates rules, state, ML, and audit stages to produce authorization decisions within **≤30ms p99 latency**.

## Architecture
```go
type DecisionEngine interface {
    Decide(ctx context.Context, req *AuthRequest) (*DecisionResponse, error)
    HealthCheck() error
    GetMetrics() *EngineMetrics
    Shutdown(ctx context.Context) error
}

type Engine struct {
    rules      rules.Engine
    state      state.Manager
    ml         ml.Inferencer
    audit      audit.Logger
    config     *EngineConfig
    metrics    observ.MetricsCollector
    
    // Idempotency cache
    idempotencyCache *cache.LRU
    cacheMutex       sync.RWMutex
}
```

## Request Processing Pipeline

### Main Decision Flow
```go
func (e *Engine) Decide(ctx context.Context, req *AuthRequest) (*DecisionResponse, error) {
    start := time.Now()
    
    // Validate request
    if err := e.validateRequest(req); err != nil {
        return e.errorResponse(req.CorrelationID, "S004_INVALID_REQUEST", err), nil
    }
    
    // Check idempotency cache
    if cached := e.checkIdempotencyCache(req.CorrelationID); cached != nil {
        e.metrics.IncIdempotencyHits()
        return cached, nil
    }
    
    // Initialize stage metrics
    stageMetrics := make(map[string]time.Duration)
    
    // Stage 1: Get account state (≤100µs p99)
    stageStart := time.Now()
    accountState, err := e.state.GetAccountState(ctx, req.PanToken)
    if err != nil {
        return e.errorResponse(req.CorrelationID, "S001_STATE_ERROR", err), nil
    }
    stageMetrics["state_get"] = time.Since(stageStart)
    
    // Stage 2: Rules evaluation (≤0.5ms p99)
    stageStart = time.Now()
    ruleResult, err := e.rules.Evaluate(ctx, req, accountState)
    if err != nil {
        return e.errorResponse(req.CorrelationID, "S002_RULES_ERROR", err), nil
    }
    stageMetrics["rules"] = time.Since(stageStart)
    
    // Early exit on hard decline
    if ruleResult.Decision == DECLINE && ruleResult.Confidence > 0.9 {
        return e.finalizeDecision(req, DECLINE, ruleResult.ReasonCode, start, stageMetrics)
    }
    
    // Stage 3: ML inference (≤3ms p99) - only for uncertain cases
    var finalDecision DecisionType
    var reasonCode string
    
    if ruleResult.Decision == APPROVE || ruleResult.Confidence < 0.8 {
        stageStart = time.Now()
        mlResult, err := e.ml.Score(ctx, req, accountState)
        stageMetrics["ml"] = time.Since(stageStart)
        
        if err != nil {
            // ML failure - fallback to rules decision
            log.Warn("ML inference failed, using rules decision", 
                "correlation_id", req.CorrelationID, 
                "error", err)
            finalDecision = ruleResult.Decision
            reasonCode = ruleResult.ReasonCode
        } else {
            finalDecision, reasonCode = e.combineDecisions(ruleResult, mlResult)
        }
    } else {
        // Trust high-confidence rules decision
        finalDecision = ruleResult.Decision
        reasonCode = ruleResult.ReasonCode
    }
    
    return e.finalizeDecision(req, finalDecision, reasonCode, start, stageMetrics)
}
```

### Decision Finalization
```go
func (e *Engine) finalizeDecision(req *AuthRequest, decision DecisionType, reasonCode string, 
    start time.Time, stageMetrics map[string]time.Duration) (*DecisionResponse, error) {
    
    // Update account state (async for approved transactions)
    if decision == APPROVE {
        go e.updateAccountStateAsync(req)
    }
    
    // Create response
    response := &DecisionResponse{
        CorrelationID:    req.CorrelationID,
        Decision:         decision,
        ReasonCode:       reasonCode,
        ProcessingTimeUs: time.Since(start).Microseconds(),
        StageMetrics:     convertStageMetrics(stageMetrics),
        Timestamp:        time.Now().UTC(),
    }
    
    // Cache response for idempotency
    e.cacheResponse(req.CorrelationID, response)
    
    // Async audit logging (≤1ms p99)
    auditStart := time.Now()
    go e.auditDecisionAsync(response, stageMetrics)
    stageMetrics["audit"] = time.Since(auditStart)
    
    // Record metrics
    e.metrics.RecordDecision(decision, reasonCode, response.ProcessingTimeUs)
    for stage, duration := range stageMetrics {
        e.metrics.RecordStageLatency(stage, duration)
    }
    
    return response, nil
}
```

## Decision Logic & Strategy

### Rules + ML Combination
```go
func (e *Engine) combineDecisions(ruleResult *rules.RuleResult, mlResult *ml.MLResult) (DecisionType, string) {
    // High confidence rules always win
    if ruleResult.Confidence > 0.95 {
        return ruleResult.Decision, ruleResult.ReasonCode
    }
    
    // ML high risk overrides approve
    if mlResult.RiskScore > 0.8 {
        return DECLINE, "M201_ML_HIGH_RISK"
    }
    
    // ML medium risk triggers review
    if mlResult.RiskScore > 0.3 {
        return REVIEW, "M202_ML_REVIEW_QUEUE"
    }
    
    // Rules approve + ML low risk = approve
    if ruleResult.Decision == APPROVE && mlResult.RiskScore < 0.1 {
        return APPROVE, ""
    }
    
    // Default to review for uncertain cases
    return REVIEW, "M203_UNCERTAIN_RISK"
}
```

### Fallback Strategies
```go
func (e *Engine) handleComponentFailure(component string, err error, req *AuthRequest) DecisionType {
    log.Error("Component failure", 
        "component", component,
        "correlation_id", req.CorrelationID,
        "error", err)
    
    // Emit alert
    e.metrics.IncComponentFailures(component)
    
    switch component {
    case "rules":
        // Rules failure - very conservative
        if req.AmountCents > 5000 {  // $50+ decline
            return DECLINE
        }
        return REVIEW
        
    case "ml":
        // ML failure - rely on rules (already handled above)
        return APPROVE  // This won't be reached
        
    case "state":
        // State failure - treat as new account (conservative)
        if req.AmountCents > 10000 {  // $100+ decline
            return DECLINE  
        }
        return REVIEW
        
    default:
        // Unknown failure - very conservative
        return DECLINE
    }
}
```

## Idempotency & Caching

### Idempotency Implementation
```go
type IdempotencyCache struct {
    cache *cache.LRU
    mutex sync.RWMutex
    ttl   time.Duration
}

func NewIdempotencyCache(size int, ttl time.Duration) *IdempotencyCache {
    return &IdempotencyCache{
        cache: cache.NewLRU(size),
        ttl:   ttl,
    }
}

func (e *Engine) checkIdempotencyCache(correlationID string) *DecisionResponse {
    e.cacheMutex.RLock()
    defer e.cacheMutex.RUnlock()
    
    if entry, found := e.idempotencyCache.Get(correlationID); found {
        cacheEntry := entry.(*CacheEntry)
        
        // Check TTL
        if time.Since(cacheEntry.Timestamp) < e.config.IdempotencyTTL {
            // Clone response to avoid mutation
            return cacheEntry.Response.Clone()
        }
        
        // Expired entry
        e.idempotencyCache.Remove(correlationID)
    }
    
    return nil
}

func (e *Engine) cacheResponse(correlationID string, response *DecisionResponse) {
    e.cacheMutex.Lock()
    defer e.cacheMutex.Unlock()
    
    entry := &CacheEntry{
        Response:  response.Clone(),
        Timestamp: time.Now(),
    }
    
    e.idempotencyCache.Add(correlationID, entry)
}
```

### Cache Management
```go
func (e *Engine) startCacheCleanup() {
    ticker := time.NewTicker(5 * time.Minute)
    go func() {
        defer ticker.Stop()
        for range ticker.C {
            e.cleanupExpiredCache()
        }
    }()
}

func (e *Engine) cleanupExpiredCache() {
    e.cacheMutex.Lock()
    defer e.cacheMutex.Unlock()
    
    now := time.Now()
    keysToRemove := make([]interface{}, 0)
    
    // Iterate through cache and find expired entries
    e.idempotencyCache.Range(func(key, value interface{}) {
        entry := value.(*CacheEntry)
        if now.Sub(entry.Timestamp) > e.config.IdempotencyTTL {
            keysToRemove = append(keysToRemove, key)
        }
    })
    
    // Remove expired entries
    for _, key := range keysToRemove {
        e.idempotencyCache.Remove(key)
    }
    
    e.metrics.RecordCacheCleanup(len(keysToRemove))
}
```

## Configuration & Tuning

### Engine Configuration
```go
type EngineConfig struct {
    // Performance tuning
    MaxConcurrentRequests int           `yaml:"max_concurrent_requests"`
    RequestTimeout        time.Duration `yaml:"request_timeout"`
    IdempotencyTTL       time.Duration `yaml:"idempotency_ttl"`
    
    // Stage timeouts
    StageTimeouts map[string]time.Duration `yaml:"stage_timeouts"`
    
    // Decision thresholds
    MLRiskThresholds struct {
        HighRisk   float64 `yaml:"high_risk"`    // 0.8
        MediumRisk float64 `yaml:"medium_risk"`  // 0.3
        LowRisk    float64 `yaml:"low_risk"`     // 0.1
    } `yaml:"ml_risk_thresholds"`
    
    // Fallback settings
    FallbackConfig struct {
        AmountThreshold int64 `yaml:"amount_threshold"`  // $100 in cents
        EnableFailOpen  bool  `yaml:"enable_fail_open"`
    } `yaml:"fallback_config"`
    
    // Cache settings
    CacheConfig struct {
        IdempotencySize int `yaml:"idempotency_size"`  // 10000 entries
    } `yaml:"cache_config"`
}
```

### Dynamic Configuration Updates
```go
func (e *Engine) UpdateConfig(newConfig *EngineConfig) error {
    // Validate new configuration
    if err := e.validateConfig(newConfig); err != nil {
        return fmt.Errorf("invalid configuration: %w", err)
    }
    
    // Apply configuration atomically
    e.configMutex.Lock()
    defer e.configMutex.Unlock()
    
    oldConfig := e.config
    e.config = newConfig
    
    // Update component configurations
    if err := e.rules.UpdateConfig(newConfig.RulesConfig); err != nil {
        e.config = oldConfig  // Rollback
        return fmt.Errorf("rules config update failed: %w", err)
    }
    
    if err := e.ml.UpdateConfig(newConfig.MLConfig); err != nil {
        e.config = oldConfig  // Rollback
        return fmt.Errorf("ML config update failed: %w", err)
    }
    
    log.Info("Engine configuration updated successfully")
    return nil
}
```

## Error Handling & Resilience

### Request Validation
```go
func (e *Engine) validateRequest(req *AuthRequest) error {
    if req.CorrelationID == "" {
        return errors.New("correlation_id is required")
    }
    
    if req.PanToken == "" {
        return errors.New("pan_token is required")
    }
    
    if req.AmountCents <= 0 {
        return errors.New("amount_cents must be positive")
    }
    
    if req.AmountCents > 10000000 {  // $100k limit
        return errors.New("amount_cents exceeds maximum")
    }
    
    if req.CurrencyCode == "" {
        return errors.New("currency_code is required")
    }
    
    if len(req.CurrencyCode) != 3 {
        return errors.New("currency_code must be 3 characters")
    }
    
    if req.MerchantID == "" {
        return errors.New("merchant_id is required")
    }
    
    return nil
}
```

### Error Response Generation
```go
func (e *Engine) errorResponse(correlationID, reasonCode string, err error) *DecisionResponse {
    // Log error for investigation
    log.Error("Engine error", 
        "correlation_id", correlationID,
        "reason_code", reasonCode,
        "error", err)
    
    // Record error metrics
    e.metrics.IncEngineErrors(reasonCode)
    
    return &DecisionResponse{
        CorrelationID:    correlationID,
        Decision:         DECLINE,
        ReasonCode:       reasonCode,
        ProcessingTimeUs: 0,  // Error occurred before processing
        Timestamp:        time.Now().UTC(),
        Error:           err.Error(),  // Include for debugging (never log PAN)
    }
}
```

### Graceful Degradation
```go
func (e *Engine) enableDegradedMode(failedComponent string) {
    log.Warn("Enabling degraded mode", "failed_component", failedComponent)
    
    e.degradedMode.Store(true)
    e.failedComponent.Store(failedComponent)
    e.metrics.SetDegradedMode(true)
    
    // Adjust timeouts and thresholds for degraded operation
    switch failedComponent {
    case "ml":
        // Rely more heavily on rules
        e.config.MLRiskThresholds.HighRisk = 0.6  // Lower threshold
        
    case "state":
        // Use conservative defaults
        e.config.FallbackConfig.AmountThreshold = 5000  // $50 limit
        
    case "audit":
        // Continue processing but log locally
        e.enableLocalAuditLog()
    }
}

func (e *Engine) disableDegradedMode() {
    if e.degradedMode.Load().(bool) {
        log.Info("Disabling degraded mode - all components healthy")
        e.degradedMode.Store(false)
        e.failedComponent.Store("")
        e.metrics.SetDegradedMode(false)
        
        // Restore normal configuration
        e.loadNormalConfig()
    }
}
```

## Testing & Validation

### Unit Testing Framework
```go
func TestDecisionPipeline(t *testing.T) {
    testCases := []struct {
        name             string
        request          *AuthRequest
        mockRulesResult  *rules.RuleResult
        mockMLResult     *ml.MLResult
        expectedDecision DecisionType
        expectedReason   string
    }{
        {
            name: "High Confidence Rules Decline",
            request: &AuthRequest{
                CorrelationID: "test-001",
                AmountCents:   100000,  // $1000
                PanToken:     "test-token",
            },
            mockRulesResult: &rules.RuleResult{
                Decision:   DECLINE,
                ReasonCode: "R002_AMOUNT_LIMIT",
                Confidence: 0.98,
            },
            expectedDecision: DECLINE,
            expectedReason:   "R002_AMOUNT_LIMIT",
        },
        // Additional test cases...
    }
    
    for _, tc := range testCases {
        t.Run(tc.name, func(t *testing.T) {
            engine := setupTestEngine()
            
            // Setup mocks
            engine.rules.(*MockRulesEngine).SetResult(tc.mockRulesResult)
            engine.ml.(*MockMLInferencer).SetResult(tc.mockMLResult)
            
            // Execute decision
            response, err := engine.Decide(context.Background(), tc.request)
            
            assert.NoError(t, err)
            assert.Equal(t, tc.expectedDecision, response.Decision)
            assert.Equal(t, tc.expectedReason, response.ReasonCode)
            assert.True(t, response.ProcessingTimeUs > 0)
        })
    }
}
```

### Performance Testing
```go
func BenchmarkDecisionPipeline(b *testing.B) {
    engine := setupBenchmarkEngine()
    request := &AuthRequest{
        CorrelationID: "bench-test",
        AmountCents:   5000,
        PanToken:     "bench-token",
        CurrencyCode: "840",
        MerchantID:   "BENCH001",
    }
    
    b.ResetTimer()
    b.RunParallel(func(pb *testing.PB) {
        for pb.Next() {
            _, err := engine.Decide(context.Background(), request)
            if err != nil {
                b.Fatal(err)
            }
        }
    })
}
```