# claude.md - HTTP/gRPC Adapter (`/cmd/adapter-http`)

## Component Purpose
REST and gRPC API adapter providing HTTP-based access to the decision engine. Handles JSON/Protobuf serialization, authentication, and API rate limiting with **≤5ms p99 adapter latency**.

## Architecture
```go
type HTTPAdapter struct {
    httpServer   *http.Server
    grpcServer   *grpc.Server
    engine       engine.DecisionEngine
    tokenizer    token.Service
    authService  auth.Service
    rateLimiter  ratelimit.Limiter
    metrics      observ.MetricsCollector
}

type APIHandler struct {
    engine       engine.DecisionEngine
    validator    *RequestValidator
    serializer   *ResponseSerializer
}
```

## REST API Implementation

### API Endpoints
```go
func (h *HTTPAdapter) setupRoutes() *mux.Router {
    r := mux.NewRouter()
    
    // Core decision endpoint
    r.HandleFunc("/v1/decisions", h.handleDecisionRequest).Methods("POST")
    
    // Health and metrics
    r.HandleFunc("/health", h.healthCheck).Methods("GET")
    r.HandleFunc("/health/deep", h.deepHealthCheck).Methods("GET")
    r.HandleFunc("/metrics", promhttp.Handler()).Methods("GET")
    
    // Admin endpoints (secured)
    admin := r.PathPrefix("/admin").Subrouter()
    admin.Use(h.requireAdminAuth)
    admin.HandleFunc("/rules/reload", h.reloadRules).Methods("POST")
    admin.HandleFunc("/config", h.getConfig).Methods("GET")
    
    // Middleware
    r.Use(h.loggingMiddleware)
    r.Use(h.metricsMiddleware)
    r.Use(h.rateLimitMiddleware)
    r.Use(h.authMiddleware)
    r.Use(h.corsMiddleware)
    
    return r
}
```

### Decision Request Handling
```go
func (h *HTTPAdapter) handleDecisionRequest(w http.ResponseWriter, r *http.Request) {
    start := time.Now()
    
    // Extract correlation ID or generate one
    correlationID := r.Header.Get("X-Correlation-ID")
    if correlationID == "" {
        correlationID = generateCorrelationID()
    }
    
    ctx := context.WithValue(r.Context(), "correlation_id", correlationID)
    
    // Parse request body
    var apiReq APIDecisionRequest
    if err := json.NewDecoder(r.Body).Decode(&apiReq); err != nil {
        h.writeErrorResponse(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
        return
    }
    
    // Validate request
    if err := h.validator.ValidateRequest(&apiReq); err != nil {
        h.writeErrorResponse(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
        return
    }
    
    // Tokenize PAN if provided
    var panToken string
    if apiReq.PAN != "" {
        token, err := h.tokenizer.TokenizePAN(ctx, apiReq.PAN)
        if err != nil {
            h.writeErrorResponse(w, http.StatusBadRequest, "TOKENIZATION_FAILED", err.Error())
            return
        }
        panToken = token
    } else if apiReq.PANToken != "" {
        panToken = apiReq.PANToken
    } else {
        h.writeErrorResponse(w, http.StatusBadRequest, "MISSING_PAN", "Either PAN or PAN token required")
        return
    }
    
    // Convert to internal format
    engineReq := &engine.AuthRequest{
        CorrelationID: correlationID,
        PanToken:      panToken,
        AmountCents:   apiReq.AmountCents,
        CurrencyCode:  apiReq.CurrencyCode,
        MerchantID:    apiReq.MerchantID,
        MCC:          apiReq.MCC,
        Location:     apiReq.Location,
        Channel:      "HTTP",
        RequestTime:  time.Now().UTC(),
    }
    
    // Call decision engine
    engineStart := time.Now()
    decision, err := h.engine.Decide(ctx, engineReq)
    if err != nil {
        h.writeErrorResponse(w, http.StatusInternalServerError, "ENGINE_ERROR", err.Error())
        return
    }
    h.metrics.RecordStageLatency("engine", time.Since(engineStart))
    
    // Build API response
    apiResp := &APIDecisionResponse{
        CorrelationID:    decision.CorrelationID,
        Decision:         decision.Decision.String(),
        ReasonCode:       decision.ReasonCode,
        ProcessingTimeMs: decision.ProcessingTimeUs / 1000,
        StageMetrics:     convertStageMetrics(decision.StageMetrics),
        Timestamp:        time.Now().UTC().Format(time.RFC3339),
    }
    
    // Set response headers
    w.Header().Set("Content-Type", "application/json")
    w.Header().Set("X-Correlation-ID", correlationID)
    w.Header().Set("X-Processing-Time-Ms", fmt.Sprintf("%d", apiResp.ProcessingTimeMs))
    
    // Write response
    w.WriteHeader(http.StatusOK)
    json.NewEncoder(w).Encode(apiResp)
    
    // Record metrics
    h.metrics.RecordTotalLatency(time.Since(start))
    h.metrics.RecordDecision(decision.Decision, decision.ReasonCode, "HTTP")
}
```

### Request/Response Models
```go
type APIDecisionRequest struct {
    PAN            string       `json:"pan,omitempty"`            // Raw PAN (will be tokenized)
    PANToken       string       `json:"pan_token,omitempty"`      // Pre-tokenized PAN
    AmountCents    int64        `json:"amount_cents"`             // Required
    CurrencyCode   string       `json:"currency_code"`            // ISO 4217 code
    MerchantID     string       `json:"merchant_id"`              // Required
    MCC            string       `json:"mcc"`                      // Merchant Category Code
    Location       *GeoLocation `json:"location,omitempty"`       // Geographic location
    DeviceID       string       `json:"device_id,omitempty"`      // Device identifier
    Channel        string       `json:"channel,omitempty"`        // Payment channel
    Metadata       map[string]interface{} `json:"metadata,omitempty"` // Additional data
}

type APIDecisionResponse struct {
    CorrelationID    string                 `json:"correlation_id"`
    Decision         string                 `json:"decision"`           // APPROVE|DECLINE|REVIEW
    ReasonCode       string                 `json:"reason_code,omitempty"`
    ProcessingTimeMs int64                  `json:"processing_time_ms"`
    StageMetrics     map[string]int64       `json:"stage_metrics,omitempty"`
    Timestamp        string                 `json:"timestamp"`
    Recommendations  []string               `json:"recommendations,omitempty"` // For REVIEW decisions
}

type GeoLocation struct {
    Latitude     float64 `json:"latitude"`
    Longitude    float64 `json:"longitude"`
    CountryCode  string  `json:"country_code"`  // ISO 3166-1 alpha-2
    StateCode    string  `json:"state_code,omitempty"`
    City         string  `json:"city,omitempty"`
}
```

## gRPC Implementation

### Service Definition
```protobuf
// /proto/decision_service.proto
syntax = "proto3";

package decision.v1;

service DecisionService {
  rpc MakeDecision(DecisionRequest) returns (DecisionResponse);
  rpc GetHealth(HealthRequest) returns (HealthResponse);
}

message DecisionRequest {
  string correlation_id = 1;
  oneof account_identifier {
    string pan = 2;           // Raw PAN (discouraged in production)
    string pan_token = 3;     // Tokenized PAN (preferred)
  }
  int64 amount_cents = 4;
  string currency_code = 5;
  string merchant_id = 6;
  string mcc = 7;
  GeoLocation location = 8;
  string device_id = 9;
  string channel = 10;
  map<string, string> metadata = 11;
}

message DecisionResponse {
  string correlation_id = 1;
  DecisionType decision = 2;
  string reason_code = 3;
  int64 processing_time_us = 4;
  StageMetrics stage_metrics = 5;
  int64 timestamp = 6;
  repeated string recommendations = 7;
}

enum DecisionType {
  DECISION_UNKNOWN = 0;
  DECISION_APPROVE = 1;
  DECISION_DECLINE = 2;
  DECISION_REVIEW = 3;
}
```

### gRPC Server Implementation
```go
type DecisionServiceServer struct {
    engine      engine.DecisionEngine
    tokenizer   token.Service
    validator   *RequestValidator
    metrics     observ.MetricsCollector
    
    decision.UnimplementedDecisionServiceServer
}

func (s *DecisionServiceServer) MakeDecision(ctx context.Context, req *decision.DecisionRequest) (*decision.DecisionResponse, error) {
    start := time.Now()
    
    // Validate request
    if err := s.validator.ValidateGRPCRequest(req); err != nil {
        return nil, status.Error(codes.InvalidArgument, err.Error())
    }
    
    // Handle PAN tokenization
    panToken := req.GetPanToken()
    if panToken == "" && req.GetPan() != "" {
        token, err := s.tokenizer.TokenizePAN(ctx, req.GetPan())
        if err != nil {
            return nil, status.Error(codes.InvalidArgument, "tokenization failed")
        }
        panToken = token
    }
    
    // Convert to internal format
    engineReq := &engine.AuthRequest{
        CorrelationID: req.CorrelationId,
        PanToken:      panToken,
        AmountCents:   req.AmountCents,
        CurrencyCode:  req.CurrencyCode,
        MerchantID:    req.MerchantId,
        MCC:          req.Mcc,
        Location:     convertGeoLocation(req.Location),
        Channel:      "gRPC",
        RequestTime:  time.Now().UTC(),
    }
    
    // Call decision engine
    engineResult, err := s.engine.Decide(ctx, engineReq)
    if err != nil {
        return nil, status.Error(codes.Internal, "engine error")
    }
    
    // Build gRPC response
    resp := &decision.DecisionResponse{
        CorrelationId:    engineResult.CorrelationID,
        Decision:         convertDecisionType(engineResult.Decision),
        ReasonCode:       engineResult.ReasonCode,
        ProcessingTimeUs: engineResult.ProcessingTimeUs,
        StageMetrics:     convertStageMetricsProto(engineResult.StageMetrics),
        Timestamp:        time.Now().Unix(),
    }
    
    s.metrics.RecordTotalLatency(time.Since(start))
    return resp, nil
}
```

## Middleware & Security

### Authentication Middleware
```go
func (h *HTTPAdapter) authMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Skip auth for health checks
        if strings.HasPrefix(r.URL.Path, "/health") {
            next.ServeHTTP(w, r)
            return
        }
        
        // Extract API key or JWT token
        authHeader := r.Header.Get("Authorization")
        if authHeader == "" {
            h.writeErrorResponse(w, http.StatusUnauthorized, "MISSING_AUTH", "Authorization header required")
            return
        }
        
        // Validate token
        claims, err := h.authService.ValidateToken(authHeader)
        if err != nil {
            h.writeErrorResponse(w, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
            return
        }
        
        // Add claims to context
        ctx := context.WithValue(r.Context(), "auth_claims", claims)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

### Rate Limiting
```go
func (h *HTTPAdapter) rateLimitMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Extract client identifier
        clientID := h.extractClientID(r)
        
        // Check rate limit
        allowed, remaining, resetTime, err := h.rateLimiter.Allow(clientID)
        if err != nil {
            log.Error("Rate limiter error", "error", err)
            // Allow request on rate limiter error
            next.ServeHTTP(w, r)
            return
        }
        
        // Set rate limit headers
        w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
        w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", resetTime.Unix()))
        
        if !allowed {
            h.writeErrorResponse(w, http.StatusTooManyRequests, "RATE_LIMITED", 
                "Rate limit exceeded")
            return
        }
        
        next.ServeHTTP(w, r)
    })
}
```

### Request Logging
```go
func (h *HTTPAdapter) loggingMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        
        // Wrap response writer to capture status code
        wrapped := &responseWriter{ResponseWriter: w, statusCode: 200}
        
        // Process request
        next.ServeHTTP(wrapped, r)
        
        // Log request (without sensitive data)
        duration := time.Since(start)
        log.Info("HTTP request completed",
            "method", r.Method,
            "path", r.URL.Path,
            "status", wrapped.statusCode,
            "duration_ms", duration.Milliseconds(),
            "correlation_id", r.Header.Get("X-Correlation-ID"),
            "client_ip", h.extractClientIP(r),
        )
        
        // Record metrics
        h.metrics.RecordHTTPRequest(r.Method, r.URL.Path, wrapped.statusCode, duration)
    })
}
```

## Configuration & Deployment

### Service Configuration
```yaml
# /cmd/adapter-http/config.yaml
http:
  port: 8080
  read_timeout: 30s
  write_timeout: 30s
  idle_timeout: 120s
  max_header_bytes: 1048576  # 1MB

grpc:
  port: 9090
  max_recv_msg_size: 4194304  # 4MB
  max_send_msg_size: 4194304  # 4MB
  connection_timeout: 120s

auth:
  jwt_secret_key: "${JWT_SECRET_KEY}"
  jwt_expiration: 24h
  api_key_header: "X-API-Key"

rate_limiting:
  enabled: true
  default_rate: 1000  # requests per minute
  burst_size: 100
  
cors:
  enabled: false  # Disable in production
  allowed_origins: ["*"]
  allowed_methods: ["GET", "POST", "OPTIONS"]
  allowed_headers: ["*"]

security:
  tls:
    enabled: true
    cert_file: "/certs/server.crt"
    key_file: "/certs/server.key"
    ca_file: "/certs/ca.crt"
```

### Error Response Format
```go
type ErrorResponse struct {
    Error       ErrorDetail `json:"error"`
    Timestamp   string      `json:"timestamp"`
    CorrelationID string    `json:"correlation_id,omitempty"`
}

type ErrorDetail struct {
    Code        string `json:"code"`
    Message     string `json:"message"`
    Details     string `json:"details,omitempty"`
}

func (h *HTTPAdapter) writeErrorResponse(w http.ResponseWriter, statusCode int, errorCode, message string) {
    correlationID := w.Header().Get("X-Correlation-ID")
    
    resp := ErrorResponse{
        Error: ErrorDetail{
            Code:    errorCode,
            Message: message,
        },
        Timestamp:     time.Now().UTC().Format(time.RFC3339),
        CorrelationID: correlationID,
    }
    
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(statusCode)
    json.NewEncoder(w).Encode(resp)
    
    // Record error metrics
    h.metrics.IncAPIErrors(errorCode, statusCode)
}
```

## Testing & Validation

### Integration Tests
```go
func TestDecisionAPIEndpoint(t *testing.T) {
    testCases := []struct {
        name           string
        request        APIDecisionRequest
        expectedStatus int
        expectedDecision string
    }{
        {
            name: "Valid Low-Risk Transaction",
            request: APIDecisionRequest{
                PAN:          "4111111111111111",
                AmountCents:  5000,  // $50.00
                CurrencyCode: "840",
                MerchantID:   "MERCHANT001",
                MCC:         "5411",
            },
            expectedStatus:   200,
            expectedDecision: "APPROVE",
        },
        // Additional test cases
    }
    
    for _, tc := range testCases {
        t.Run(tc.name, func(t *testing.T) {
            jsonBody, _ := json.Marshal(tc.request)
            
            req := httptest.NewRequest("POST", "/v1/decisions", bytes.NewReader(jsonBody))
            req.Header.Set("Content-Type", "application/json")
            req.Header.Set("Authorization", "Bearer "+testJWT)
            
            recorder := httptest.NewRecorder()
            adapter.Handler().ServeHTTP(recorder, req)
            
            assert.Equal(t, tc.expectedStatus, recorder.Code)
            
            if recorder.Code == 200 {
                var resp APIDecisionResponse
                err := json.Unmarshal(recorder.Body.Bytes(), &resp)
                assert.NoError(t, err)
                assert.Equal(t, tc.expectedDecision, resp.Decision)
            }
        })
    }
}
```

### Performance Tests
```go
func BenchmarkHTTPDecisionEndpoint(b *testing.B) {
    request := APIDecisionRequest{
        PANToken:     "vault:v1:test-token",
        AmountCents:  10000,
        CurrencyCode: "840",
        MerchantID:   "BENCH_MERCHANT",
        MCC:         "5999",
    }
    
    jsonBody, _ := json.Marshal(request)
    
    b.ResetTimer()
    b.RunParallel(func(pb *testing.PB) {
        for pb.Next() {
            req := httptest.NewRequest("POST", "/v1/decisions", bytes.NewReader(jsonBody))
            req.Header.Set("Content-Type", "application/json")
            req.Header.Set("Authorization", "Bearer "+testJWT)
            
            recorder := httptest.NewRecorder()
            adapter.Handler().ServeHTTP(recorder, req)
            
            if recorder.Code != 200 {
                b.Fatal("Unexpected status code:", recorder.Code)
            }
        }
    })
}
```