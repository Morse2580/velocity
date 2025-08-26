# claude.md - ML Inference Engine (`/internal/ml`)

## Component Purpose
Ultra-fast ONNX model inference for fraud detection with **≤3ms p99 latency**. Uses lightweight models trained offline for real-time risk scoring.

## Architecture
```go
type MLInferencer interface {
    Score(ctx context.Context, req *AuthRequest, state *AccountState) (*MLResult, error)
    LoadModel(ctx context.Context, modelPath string) error
    GetModelInfo() *ModelInfo
    HealthCheck() error
}

type ONNXInferencer struct {
    session     *onnxruntime.AdvancedSession
    modelInfo   *ModelInfo
    featureBuilder *FeatureBuilder
    circuitBreaker *CircuitBreaker
    metrics     observ.MetricsCollector
}

type MLResult struct {
    RiskScore      float64           `json:"risk_score"`      // 0.0-1.0
    ModelVersion   string            `json:"model_version"`
    FeatureCount   int               `json:"feature_count"`
    InferenceTime  time.Duration     `json:"inference_time"`
    Features       map[string]float64 `json:"features,omitempty"`  // For debugging only
}
```

## ONNX Runtime Integration

### Session Management
```go
func NewONNXInferencer(modelPath string, config *MLConfig) (*ONNXInferencer, error) {
    // Configure ONNX runtime for performance
    sessionOptions, err := onnxruntime.NewSessionOptions()
    if err != nil {
        return nil, err
    }
    
    // Optimization settings for speed
    sessionOptions.SetIntraOpNumThreads(4)       // Use 4 threads max
    sessionOptions.SetInterOpNumThreads(1)       // No parallel ops
    sessionOptions.SetGraphOptimizationLevel(onnxruntime.AllOptimizations)
    sessionOptions.SetExecutionMode(onnxruntime.Sequential)  // Sequential execution
    
    // Create session
    session, err := onnxruntime.NewAdvancedSession(modelPath, 
        []string{"float_input"}, 
        []string{"probabilities"}, 
        [][]int64{{1, config.FeatureCount}},  // Input shape
        sessionOptions)
    if err != nil {
        return nil, fmt.Errorf("failed to create ONNX session: %w", err)
    }
    
    return &ONNXInferencer{
        session:        session,
        featureBuilder: NewFeatureBuilder(),
        circuitBreaker: NewCircuitBreaker(config.CircuitBreaker),
        metrics:        observ.NewMetricsCollector(),
    }, nil
}
```

### Feature Vector Construction
```go
type FeatureBuilder struct {
    featureVector []float32  // Reused buffer
    featureNames  []string   // Feature order from model manifest
}

func (fb *FeatureBuilder) BuildFeatures(req *AuthRequest, state *AccountState) ([]float32, error) {
    // Reuse existing buffer to avoid allocation
    if cap(fb.featureVector) < len(fb.featureNames) {
        fb.featureVector = make([]float32, len(fb.featureNames))
    }
    fb.featureVector = fb.featureVector[:len(fb.featureNames)]
    
    features := map[string]float32{
        // Transaction features (8 features)
        "amount_log":          float32(math.Log1p(float64(req.AmountCents))),
        "amount_zscore":       fb.computeAmountZScore(req.AmountCents, state),
        "hour_of_day":         float32(req.RequestTime.Hour()),
        "day_of_week":         float32(req.RequestTime.Weekday()),
        "is_weekend":          fb.boolToFloat(req.RequestTime.Weekday() >= 5),
        "mcc_risk_score":      fb.getMCCRiskScore(req.MCC),
        "currency_risk":       fb.getCurrencyRisk(req.CurrencyCode),
        "channel_risk":        fb.getChannelRisk(req.Channel),
        
        // Velocity features (12 features)
        "txn_count_30s":       float32(state.VelocityWindows["30s"].TxnCount),
        "txn_count_5m":        float32(state.VelocityWindows["5m"].TxnCount),
        "txn_count_1h":        float32(state.VelocityWindows["1h"].TxnCount),
        "txn_count_24h":       float32(state.VelocityWindows["24h"].TxnCount),
        "amount_sum_30s":      float32(state.VelocityWindows["30s"].AmountSum),
        "amount_sum_5m":       float32(state.VelocityWindows["5m"].AmountSum),
        "amount_sum_1h":       float32(state.VelocityWindows["1h"].AmountSum),
        "amount_sum_24h":      float32(state.VelocityWindows["24h"].AmountSum),
        "unique_merchants_1h": float32(state.VelocityWindows["1h"].UniqueMerchants),
        "unique_merchants_24h": float32(state.VelocityWindows["24h"].UniqueMerchants),
        "unique_locations_1h": float32(state.VelocityWindows["1h"].UniqueLocations),
        "unique_locations_24h": float32(state.VelocityWindows["24h"].UniqueLocations),
        
        // Contextual features (8 features)
        "time_since_last_txn": float32(req.RequestTime.Sub(state.LastTxnTime).Minutes()),
        "location_distance":   fb.computeLocationDistance(req.Location, state.LastLocation),
        "amount_vs_avg_1h":    fb.computeAmountVsAverage(req.AmountCents, state, "1h"),
        "amount_vs_avg_24h":   fb.computeAmountVsAverage(req.AmountCents, state, "24h"),
        "merchant_first_seen": fb.boolToFloat(fb.isFirstTimeMerchant(req.MerchantID, state)),
        "location_first_seen": fb.boolToFloat(fb.isFirstTimeLocation(req.Location, state)),
        "unusual_time":        fb.computeUnusualTime(req.RequestTime, state),
        "cross_border":        fb.boolToFloat(fb.isCrossBorder(req, state)),
    }
    
    // Pack features into vector in correct order
    for i, name := range fb.featureNames {
        if value, exists := features[name]; exists {
            fb.featureVector[i] = value
        } else {
            fb.featureVector[i] = 0.0  // Missing features default to 0
        }
    }
    
    return fb.featureVector, nil
}
```

### Model Inference
```go
func (onnx *ONNXInferencer) Score(ctx context.Context, req *AuthRequest, state *AccountState) (*MLResult, error) {
    inferenceStart := time.Now()
    
    // Check circuit breaker
    if onnx.circuitBreaker.IsOpen() {
        return nil, ErrMLServiceUnavailable
    }
    
    // Build feature vector
    featureStart := time.Now()
    features, err := onnx.featureBuilder.BuildFeatures(req, state)
    if err != nil {
        onnx.circuitBreaker.RecordFailure()
        return nil, fmt.Errorf("feature building failed: %w", err)
    }
    onnx.metrics.RecordStageLatency("feature_building", time.Since(featureStart))
    
    // Prepare input tensor
    inputTensor, err := onnxruntime.NewTensor(onnxruntime.NewShape(1, len(features)), features)
    if err != nil {
        onnx.circuitBreaker.RecordFailure()
        return nil, fmt.Errorf("tensor creation failed: %w", err)
    }
    defer inputTensor.Destroy()
    
    // Run inference with timeout
    inferenceCtx, cancel := context.WithTimeout(ctx, 3*time.Millisecond)
    defer cancel()
    
    modelStart := time.Now()
    outputs, err := onnx.session.Run([]onnxruntime.Value{inputTensor})
    if err != nil {
        onnx.circuitBreaker.RecordFailure()
        return nil, fmt.Errorf("model inference failed: %w", err)
    }
    defer func() {
        for _, output := range outputs {
            output.Destroy()
        }
    }()
    onnx.metrics.RecordStageLatency("model_inference", time.Since(modelStart))
    
    // Extract probability scores
    outputData := outputs[0].GetData().([]float32)
    riskScore := float64(outputData[1])  // Probability of fraud (index 1)
    
    onnx.circuitBreaker.RecordSuccess()
    
    result := &MLResult{
        RiskScore:     riskScore,
        ModelVersion:  onnx.modelInfo.Version,
        FeatureCount:  len(features),
        InferenceTime: time.Since(inferenceStart),
    }
    
    // Record metrics
    onnx.metrics.RecordInferenceLatency(result.InferenceTime)
    onnx.metrics.RecordRiskScore(riskScore)
    
    return result, nil
}
```

## Model Management

### Model Loading & Validation
```go
func (onnx *ONNXInferencer) LoadModel(ctx context.Context, modelPath string) error {
    // Load model manifest
    manifestPath := filepath.Join(filepath.Dir(modelPath), "manifest.json")
    manifestData, err := ioutil.ReadFile(manifestPath)
    if err != nil {
        return fmt.Errorf("failed to read manifest: %w", err)
    }
    
    var manifest ModelManifest
    if err := json.Unmarshal(manifestData, &manifest); err != nil {
        return fmt.Errorf("failed to parse manifest: %w", err)
    }
    
    // Validate model file hash
    modelData, err := ioutil.ReadFile(modelPath)
    if err != nil {
        return fmt.Errorf("failed to read model: %w", err)
    }
    
    hash := sha256.Sum256(modelData)
    if hex.EncodeToString(hash[:]) != manifest.SHA256 {
        return fmt.Errorf("model hash mismatch: file corrupted or tampered")
    }
    
    // Load new session
    newSession, err := onnx.createSession(modelPath, &manifest)
    if err != nil {
        return fmt.Errorf("failed to create new session: %w", err)
    }
    
    // Validate model performance with test cases
    if err := onnx.validateModelPerformance(newSession, &manifest); err != nil {
        newSession.Destroy()
        return fmt.Errorf("model validation failed: %w", err)
    }
    
    // Atomic swap of sessions
    oldSession := onnx.session
    onnx.session = newSession
    onnx.modelInfo = &ModelInfo{
        Version:      manifest.Version,
        SHA256:       manifest.SHA256,
        FeatureNames: manifest.Features,
        LoadedAt:     time.Now().UTC(),
    }
    
    if oldSession != nil {
        oldSession.Destroy()
    }
    
    log.Info("Model loaded successfully", 
        "version", manifest.Version,
        "features", len(manifest.Features),
        "hash", manifest.SHA256[:8])
    
    return nil
}
```

### Model Validation
```go
func (onnx *ONNXInferencer) validateModelPerformance(session *onnxruntime.AdvancedSession, manifest *ModelManifest) error {
    // Test with known good inputs
    testCases := []struct {
        name     string
        features []float32
        expected float64  // Expected risk score range
        tolerance float64
    }{
        {
            name:     "Low Risk Transaction",
            features: generateLowRiskFeatures(),
            expected: 0.05,  // Should be low risk
            tolerance: 0.10,
        },
        {
            name:     "High Risk Transaction", 
            features: generateHighRiskFeatures(),
            expected: 0.85,  // Should be high risk
            tolerance: 0.15,
        },
    }
    
    for _, tc := range testCases {
        inputTensor, err := onnxruntime.NewTensor(onnxruntime.NewShape(1, len(tc.features)), tc.features)
        if err != nil {
            return err
        }
        defer inputTensor.Destroy()
        
        outputs, err := session.Run([]onnxruntime.Value{inputTensor})
        if err != nil {
            return fmt.Errorf("validation failed for %s: %w", tc.name, err)
        }
        defer func() {
            for _, output := range outputs {
                output.Destroy()
            }
        }()
        
        score := float64(outputs[0].GetData().([]float32)[1])
        if math.Abs(score-tc.expected) > tc.tolerance {
            return fmt.Errorf("validation failed for %s: expected ~%f, got %f", tc.name, tc.expected, score)
        }
    }
    
    return nil
}
```

## Performance Optimization

### Memory Management
```go
// Buffer pool for feature vectors to avoid allocations
type FeatureBufferPool struct {
    pool sync.Pool
}

func NewFeatureBufferPool(featureCount int) *FeatureBufferPool {
    return &FeatureBufferPool{
        pool: sync.Pool{
            New: func() interface{} {
                return make([]float32, featureCount)
            },
        },
    }
}

func (fp *FeatureBufferPool) Get() []float32 {
    return fp.pool.Get().([]float32)
}

func (fp *FeatureBufferPool) Put(buf []float32) {
    // Clear buffer before returning to pool
    for i := range buf {
        buf[i] = 0
    }
    fp.pool.Put(buf)
}
```

### Circuit Breaker
```go
type CircuitBreaker struct {
    maxFailures   int32
    resetTimeout  time.Duration
    failureCount  int32
    lastFailTime  time.Time
    state         int32  // 0=closed, 1=open, 2=half-open
    mutex         sync.RWMutex
}

func (cb *CircuitBreaker) IsOpen() bool {
    cb.mutex.RLock()
    defer cb.mutex.RUnlock()
    
    if cb.state == 1 && time.Since(cb.lastFailTime) > cb.resetTimeout {
        cb.state = 2  // Half-open
    }
    
    return cb.state == 1
}

func (cb *CircuitBreaker) RecordSuccess() {
    cb.mutex.Lock()
    defer cb.mutex.Unlock()
    
    cb.failureCount = 0
    if cb.state == 2 {  // Half-open -> closed
        cb.state = 0
    }
}

func (cb *CircuitBreaker) RecordFailure() {
    cb.mutex.Lock()
    defer cb.mutex.Unlock()
    
    cb.failureCount++
    cb.lastFailTime = time.Now()
    
    if cb.failureCount >= cb.maxFailures {
        cb.state = 1  // Open circuit
    }
}
```

## Monitoring & Observability

### ML-Specific Metrics
```go
var (
    MLInferenceLatency = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "ml_inference_duration_seconds",
            Help:    "ML model inference latency",
            Buckets: []float64{0.001, 0.002, 0.003, 0.005, 0.01, 0.02, 0.05},
        },
    )
    
    MLRiskScoreDistribution = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "ml_risk_score",
            Help:    "Distribution of ML risk scores",
            Buckets: []float64{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9},
        },
    )
    
    MLCircuitBreakerState = prometheus.NewGauge(
        prometheus.GaugeOpts{
            Name: "ml_circuit_breaker_state",
            Help: "ML circuit breaker state (0=closed, 1=open, 2=half-open)",
        },
    )
    
    MLModelInfo = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "ml_model_info",
            Help: "Information about loaded ML model",
        },
        []string{"version", "hash"},
    )
)
```

### Health Checks
```go
func (onnx *ONNXInferencer) HealthCheck() error {
    // Quick inference test with dummy data
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
    defer cancel()
    
    dummyFeatures := make([]float32, len(onnx.modelInfo.FeatureNames))
    inputTensor, err := onnxruntime.NewTensor(onnxruntime.NewShape(1, len(dummyFeatures)), dummyFeatures)
    if err != nil {
        return fmt.Errorf("health check tensor creation failed: %w", err)
    }
    defer inputTensor.Destroy()
    
    outputs, err := onnx.session.Run([]onnxruntime.Value{inputTensor})
    if err != nil {
        return fmt.Errorf("health check inference failed: %w", err)
    }
    
    for _, output := range outputs {
        output.Destroy()
    }
    
    return nil
}
```