# claude.md - Tokenization Service (`/internal/token`)

## Component Purpose
Secure PAN tokenization using Vault Transit engine with HSM backing. Ensures PAN never enters the decision engine core.

## Architecture
```go
type TokenService interface {
    TokenizePAN(ctx context.Context, pan string) (token string, err error)
    DetokenizePAN(ctx context.Context, token string) (pan string, err error)  // Adapters only
    RotateKeys(ctx context.Context) error
    GetKeyInfo(ctx context.Context) (*KeyInfo, error)
}

type VaultTokenizer struct {
    client    *vault.Client
    transitKey string
    fallback  TokenService  // HMAC fallback for development
}
```

## Vault Transit Integration

### Transit Engine Setup
```go
// Vault Transit configuration
func (vt *VaultTokenizer) setupTransitEngine() error {
    // Enable transit engine
    err := vt.client.Sys().Mount("transit", &vault.MountInput{
        Type: "transit",
        Config: vault.MountConfigInput{
            DefaultLeaseTTL: "0",  // No TTL for encryption keys
            MaxLeaseTTL:     "0",
        },
    })
    
    // Create encryption key backed by HSM
    _, err = vt.client.Logical().Write("transit/keys/"+vt.transitKey, map[string]interface{}{
        "type":     "aes256-gcm96",
        "derived":  false,
        "exportable": false,  // Key cannot be exported
    })
    
    return err
}
```

### Tokenization Operations
```go
func (vt *VaultTokenizer) TokenizePAN(ctx context.Context, pan string) (string, error) {
    // Validate PAN format first
    if !isValidPAN(pan) {
        return "", ErrInvalidPAN
    }
    
    // Encrypt using Vault Transit
    data := map[string]interface{}{
        "plaintext": base64.StdEncoding.EncodeToString([]byte(pan)),
        "context":   base64.StdEncoding.EncodeToString([]byte("payment-auth")),
    }
    
    resp, err := vt.client.Logical().WriteWithContext(ctx, 
        fmt.Sprintf("transit/encrypt/%s", vt.transitKey), data)
    if err != nil {
        return "", fmt.Errorf("vault encryption failed: %w", err)
    }
    
    ciphertext := resp.Data["ciphertext"].(string)
    
    // Return token prefixed for identification
    return fmt.Sprintf("vault:v1:%s", ciphertext), nil
}
```

## Development Fallback (HMAC)

### Local Development Mode
```go
type HMACTokenizer struct {
    secret []byte
    prefix string  // "dev:" prefix for identification
}

func (ht *HMACTokenizer) TokenizePAN(ctx context.Context, pan string) (string, error) {
    // WARNING: Development mode only - logs alert
    log.Warn("Using HMAC tokenization - DEVELOPMENT MODE ONLY")
    
    mac := hmac.New(sha256.New, ht.secret)
    mac.Write([]byte(pan))
    hash := hex.EncodeToString(mac.Sum(nil))
    
    return fmt.Sprintf("%s%s", ht.prefix, hash), nil
}
```

## Security Controls

### PAN Validation
```go
func isValidPAN(pan string) bool {
    // Remove any spaces or dashes
    pan = strings.ReplaceAll(strings.ReplaceAll(pan, " ", ""), "-", "")
    
    // Check length (13-19 digits)
    if len(pan) < 13 || len(pan) > 19 {
        return false
    }
    
    // Verify all characters are digits
    for _, char := range pan {
        if char < '0' || char > '9' {
            return false
        }
    }
    
    // Luhn algorithm validation
    return luhnCheck(pan)
}

func luhnCheck(pan string) bool {
    var sum int
    alternate := false
    
    // Process digits from right to left
    for i := len(pan) - 1; i >= 0; i-- {
        digit := int(pan[i] - '0')
        
        if alternate {
            digit *= 2
            if digit > 9 {
                digit = digit/10 + digit%10
            }
        }
        
        sum += digit
        alternate = !alternate
    }
    
    return sum%10 == 0
}
```

### Audit & Compliance
```go
type TokenAuditEvent struct {
    Timestamp     time.Time `json:"timestamp"`
    Operation     string    `json:"operation"`    // tokenize, detokenize
    CorrelationID string    `json:"correlation_id"`
    Success       bool      `json:"success"`
    ErrorCode     string    `json:"error_code,omitempty"`
    // NOTE: Never log PAN or token values
}

func (vt *VaultTokenizer) auditOperation(op string, correlationID string, success bool, err error) {
    event := TokenAuditEvent{
        Timestamp:     time.Now().UTC(),
        Operation:     op,
        CorrelationID: correlationID,
        Success:       success,
    }
    
    if err != nil {
        event.ErrorCode = classifyError(err)
    }
    
    vt.auditLogger.Log(event)
}
```

## Error Handling & Circuit Breaker

### Vault Circuit Breaker
```go
type VaultCircuitBreaker struct {
    maxFailures  int
    resetTimeout time.Duration
    failureCount int32
    lastFailTime time.Time
    state       int32  // 0=closed, 1=open, 2=half-open
}

func (vt *VaultTokenizer) TokenizePAN(ctx context.Context, pan string) (string, error) {
    // Check circuit breaker state
    if vt.circuitBreaker.IsOpen() {
        // Fallback to cached tokens or graceful degradation
        return "", ErrVaultUnavailable
    }
    
    token, err := vt.doTokenization(ctx, pan)
    if err != nil {
        vt.circuitBreaker.RecordFailure()
        return "", err
    }
    
    vt.circuitBreaker.RecordSuccess()
    return token, nil
}
```

### Fallback Strategy
1. **Primary:** Vault Transit with HSM
2. **Fallback 1:** Vault Transit without HSM (degraded mode)
3. **Fallback 2:** Local HMAC (development only - alerts fired)
4. **Failure Mode:** Reject transactions (fail secure)

## Key Rotation

### Automated Key Rotation
```go
func (vt *VaultTokenizer) RotateKeys(ctx context.Context) error {
    // Create new key version
    _, err := vt.client.Logical().WriteWithContext(ctx,
        fmt.Sprintf("transit/keys/%s/rotate", vt.transitKey), nil)
    if err != nil {
        return fmt.Errorf("key rotation failed: %w", err)
    }
    
    // Audit the rotation
    vt.auditLogger.Log(KeyRotationEvent{
        Timestamp: time.Now().UTC(),
        KeyName:   vt.transitKey,
        Success:   true,
    })
    
    return nil
}
```

### Rotation Schedule
- **Automatic:** Every 90 days via cron job
- **Emergency:** On-demand rotation for security incidents  
- **Compliance:** Annual rotation for PCI DSS requirements

## Testing & Validation

### Token Format Validation
```go
func TestTokenFormats(t *testing.T) {
    testCases := []struct {
        name     string
        pan      string
        expected string  // Format pattern, not actual value
    }{
        {"Visa", "4111111111111111", "vault:v1:vault:v1:*"},
        {"MasterCard", "5555555555554444", "vault:v1:vault:v1:*"},
        {"Amex", "371449635398431", "vault:v1:vault:v1:*"},
    }
    
    for _, tc := range testCases {
        t.Run(tc.name, func(t *testing.T) {
            token, err := tokenizer.TokenizePAN(ctx, tc.pan)
            assert.NoError(t, err)
            assert.Regexp(t, tc.expected, token)
            
            // Verify deterministic tokenization
            token2, err := tokenizer.TokenizePAN(ctx, tc.pan)
            assert.NoError(t, err)
            assert.Equal(t, token, token2)
        })
    }
}
```

### Security Testing
```go
func TestPANNeverLogged(t *testing.T) {
    // Capture all log output
    logCapture := &bytes.Buffer{}
    log.SetOutput(logCapture)
    
    testPAN := "4111111111111111"
    _, err := tokenizer.TokenizePAN(ctx, testPAN)
    assert.NoError(t, err)
    
    // Verify PAN never appears in logs
    logOutput := logCapture.String()
    assert.NotContains(t, logOutput, testPAN)
    assert.NotContains(t, logOutput, "4111111111111111")
}
```