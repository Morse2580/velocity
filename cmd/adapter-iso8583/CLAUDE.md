# claude.md - ISO 8583 Adapter (`/cmd/adapter-iso8583`)

## Component Purpose
High-performance ISO 8583 message adapter for card payment networks. Handles message parsing, PAN tokenization, and protocol translation with **≤2ms p99 parsing latency**.

## Architecture
```go
type ISO8583Adapter struct {
    server        *tcp.Server
    engine        engine.DecisionEngine
    tokenizer     token.Service
    msgProcessor  *MessageProcessor
    connPool      *ConnectionPool
    metrics       observ.MetricsCollector
}

type MessageProcessor struct {
    spec         *iso8583.MessageSpec
    fieldMapper  *FieldMapper
    validator    *MessageValidator
}
```

## ISO 8583 Implementation

### Message Specification
```go
// Using moov-io/iso8583 with custom spec
func createISO8583Spec() *iso8583.MessageSpec {
    spec := &iso8583.MessageSpec{
        Name: "Payment Decision Engine v1",
        Fields: map[int]field.Field{
            0: field.NewString(&field.Spec{
                Length:      4,
                Description: "Message Type Indicator",
                Enc:         encoding.ASCII,
            }),
            2: field.NewString(&field.Spec{
                Length:      19,
                Description: "Primary Account Number",
                Enc:         encoding.ASCII,
                Pref:        prefix.ASCII.LL,
            }),
            3: field.NewString(&field.Spec{
                Length:      6,
                Description: "Processing Code", 
                Enc:         encoding.ASCII,
            }),
            4: field.NewString(&field.Spec{
                Length:      12,
                Description: "Amount, Transaction",
                Enc:         encoding.ASCII,
            }),
            7: field.NewString(&field.Spec{
                Length:      10,
                Description: "Transmission Date & Time",
                Enc:         encoding.ASCII,
            }),
            11: field.NewString(&field.Spec{
                Length:      6,
                Description: "Systems Trace Audit Number",
                Enc:         encoding.ASCII,
            }),
            // Additional fields 12-49 for comprehensive support
        },
    }
    
    return spec
}
```

### Request Processing Pipeline
```go
func (iso *ISO8583Adapter) ProcessMessage(ctx context.Context, rawMsg []byte) ([]byte, error) {
    start := time.Now()
    
    // Stage 1: Parse ISO 8583 message
    parseStart := time.Now()
    msg, err := iso.msgProcessor.Parse(rawMsg)
    if err != nil {
        iso.metrics.IncParseErrors()
        return iso.buildErrorResponse("S001_PARSE_ERROR", "")
    }
    iso.metrics.RecordStageLatency("parse", time.Since(parseStart))
    
    // Stage 2: Validate message format
    if err := iso.msgProcessor.Validate(msg); err != nil {
        return iso.buildErrorResponse("S002_INVALID_MESSAGE", msg.Field(11).(string))
    }
    
    // Stage 3: Extract and tokenize PAN
    tokenStart := time.Now()
    pan := msg.Field(2).(string)
    panToken, err := iso.tokenizer.TokenizePAN(ctx, pan)
    if err != nil {
        iso.metrics.IncTokenizationErrors()
        return iso.buildErrorResponse("S003_TOKENIZATION_ERROR", msg.Field(11).(string))
    }
    iso.metrics.RecordStageLatency("tokenization", time.Since(tokenStart))
    
    // Stage 4: Convert to internal format
    authReq, err := iso.mapToAuthRequest(msg, panToken)
    if err != nil {
        return iso.buildErrorResponse("S004_MAPPING_ERROR", msg.Field(11).(string))
    }
    
    // Stage 5: Call decision engine
    engineStart := time.Now()
    decision, err := iso.engine.Decide(ctx, authReq)
    if err != nil {
        return iso.buildErrorResponse("S005_ENGINE_ERROR", msg.Field(11).(string))
    }
    iso.metrics.RecordStageLatency("engine", time.Since(engineStart))
    
    // Stage 6: Build ISO 8583 response
    respMsg, err := iso.buildISO8583Response(msg, decision)
    if err != nil {
        return iso.buildErrorResponse("S006_RESPONSE_BUILD_ERROR", msg.Field(11).(string))
    }
    
    // Record total processing time
    iso.metrics.RecordTotalLatency(time.Since(start))
    
    return respMsg, nil
}
```

## Message Mapping & Conversion

### ISO 8583 to Internal Format
```go
func (iso *ISO8583Adapter) mapToAuthRequest(msg *iso8583.Message, panToken string) (*engine.AuthRequest, error) {
    // Extract required fields
    processingCode := msg.Field(3).(string)
    amountStr := msg.Field(4).(string)
    stan := msg.Field(11).(string)
    
    // Parse amount (12 digits, implied 2 decimal places)
    amount, err := strconv.ParseInt(amountStr, 10, 64)
    if err != nil {
        return nil, fmt.Errorf("invalid amount format: %s", amountStr)
    }
    
    // Build correlation ID from STAN + timestamp
    correlationID := fmt.Sprintf("ISO_%s_%d", stan, time.Now().Unix())
    
    return &engine.AuthRequest{
        CorrelationID: correlationID,
        PanToken:      panToken,
        AmountCents:   amount,
        CurrencyCode:  iso.extractCurrency(msg),
        MerchantID:    iso.extractMerchantID(msg),
        MCC:          iso.extractMCC(msg),
        Location:     iso.extractLocation(msg),
        Channel:      "ISO8583",
        RequestTime:  time.Now().UTC(),
    }, nil
}

func (iso *ISO8583Adapter) extractCurrency(msg *iso8583.Message) string {
    // Field 49 - Currency Code, Transaction
    if field49 := msg.Field(49); field49 != nil {
        return field49.(string)
    }
    return "840"  // Default to USD
}

func (iso *ISO8583Adapter) extractMCC(msg *iso8583.Message) string {
    // Field 18 - Merchant Type (MCC)
    if field18 := msg.Field(18); field18 != nil {
        return field18.(string)
    }
    return "0000"  // Unknown MCC
}
```

### Response Message Building
```go
func (iso *ISO8583Adapter) buildISO8583Response(reqMsg *iso8583.Message, decision *engine.DecisionResponse) ([]byte, error) {
    respMsg := iso8583.NewMessage(iso.msgProcessor.spec)
    
    // Set MTI (0110 = Authorization Response)
    respMsg.MTI("0110")
    
    // Echo back key fields
    respMsg.Field(2, reqMsg.Field(2))   // PAN (will be masked in logs)
    respMsg.Field(3, reqMsg.Field(3))   // Processing Code
    respMsg.Field(4, reqMsg.Field(4))   // Amount
    respMsg.Field(7, reqMsg.Field(7))   // Transmission Date/Time
    respMsg.Field(11, reqMsg.Field(11)) // STAN
    
    // Set response code based on decision
    responseCode := iso.mapDecisionToResponseCode(decision.Decision, decision.ReasonCode)
    respMsg.Field(39, responseCode)
    
    // Add processing time in field 63 (private use)
    processingTimeMs := decision.ProcessingTimeUs / 1000
    respMsg.Field(63, fmt.Sprintf("PT:%d", processingTimeMs))
    
    // Pack message
    packed, err := respMsg.Pack()
    if err != nil {
        return nil, fmt.Errorf("failed to pack response: %w", err)
    }
    
    return packed, nil
}

func (iso *ISO8583Adapter) mapDecisionToResponseCode(decision engine.DecisionType, reasonCode string) string {
    switch decision {
    case engine.APPROVE:
        return "00"  // Approved
    case engine.DECLINE:
        // Map reason codes to standard ISO response codes
        switch {
        case strings.HasPrefix(reasonCode, "R001"):  // Velocity
            return "65"  // Exceeds withdrawal frequency limit
        case strings.HasPrefix(reasonCode, "R002"):  // Amount
            return "61"  // Exceeds withdrawal amount limit  
        case strings.HasPrefix(reasonCode, "R003"):  // Geographic
            return "57"  // Transaction not permitted to cardholder
        case strings.HasPrefix(reasonCode, "M201"):  // ML High Risk
            return "59"  // Suspected fraud
        default:
            return "96"  // System malfunction
        }
    case engine.REVIEW:
        return "01"  // Refer to card issuer
    default:
        return "96"  // System malfunction
    }
}
```

## TCP Server & Connection Management

### Server Configuration
```go
type ServerConfig struct {
    Port                int           `yaml:"port"`
    MaxConnections     int           `yaml:"max_connections"`
    ReadTimeout        time.Duration `yaml:"read_timeout"`
    WriteTimeout       time.Duration `yaml:"write_timeout"`
    IdleTimeout        time.Duration `yaml:"idle_timeout"`
    KeepAlive          bool          `yaml:"keep_alive"`
    TCPNoDelay         bool          `yaml:"tcp_no_delay"`
}

func (iso *ISO8583Adapter) startTCPServer(config *ServerConfig) error {
    listener, err := net.Listen("tcp", fmt.Sprintf(":%d", config.Port))
    if err != nil {
        return fmt.Errorf("failed to start TCP listener: %w", err)
    }
    
    iso.listener = listener
    
    for {
        conn, err := listener.Accept()
        if err != nil {
            if iso.isShuttingDown() {
                return nil
            }
            log.Error("Failed to accept connection", err)
            continue
        }
        
        // Configure connection
        tcpConn := conn.(*net.TCPConn)
        tcpConn.SetKeepAlive(config.KeepAlive)
        tcpConn.SetNoDelay(config.TCPNoDelay)
        tcpConn.SetReadDeadline(time.Now().Add(config.ReadTimeout))
        tcpConn.SetWriteDeadline(time.Now().Add(config.WriteTimeout))
        
        // Handle connection in goroutine
        go iso.handleConnection(tcpConn)
    }
}
```

### Connection Handling
```go
func (iso *ISO8583Adapter) handleConnection(conn net.Conn) {
    defer conn.Close()
    
    iso.connPool.Add(conn)
    defer iso.connPool.Remove(conn)
    
    reader := bufio.NewReader(conn)
    
    for {
        // Read message length header (assuming 2-byte length)
        lenBytes := make([]byte, 2)
        _, err := io.ReadFull(reader, lenBytes)
        if err != nil {
            if err != io.EOF {
                log.Error("Failed to read length header", err)
            }
            return
        }
        
        msgLen := binary.BigEndian.Uint16(lenBytes)
        if msgLen > 8192 {  // Reasonable message size limit
            log.Warn("Message too large", "length", msgLen)
            return
        }
        
        // Read message body
        msgBytes := make([]byte, msgLen)
        _, err = io.ReadFull(reader, msgBytes)
        if err != nil {
            log.Error("Failed to read message body", err)
            return
        }
        
        // Process message
        ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
        response, err := iso.ProcessMessage(ctx, msgBytes)
        cancel()
        
        if err != nil {
            log.Error("Message processing failed", err)
            // Send error response if possible
            continue
        }
        
        // Send response
        respLen := make([]byte, 2)
        binary.BigEndian.PutUint16(respLen, uint16(len(response)))
        
        _, err = conn.Write(respLen)
        if err != nil {
            log.Error("Failed to write response length", err)
            return
        }
        
        _, err = conn.Write(response)
        if err != nil {
            log.Error("Failed to write response", err)
            return
        }
    }
}
```

## Security & Compliance

### TLS Configuration
```go
func (iso *ISO8583Adapter) setupTLS(config *TLSConfig) (*tls.Config, error) {
    cert, err := tls.LoadX509KeyPair(config.CertFile, config.KeyFile)
    if err != nil {
        return nil, fmt.Errorf("failed to load certificate: %w", err)
    }
    
    // Load CA certificates for client verification
    caCert, err := ioutil.ReadFile(config.CAFile)
    if err != nil {
        return nil, fmt.Errorf("failed to load CA certificate: %w", err)
    }
    
    caCertPool := x509.NewCertPool()
    caCertPool.AppendCertsFromPEM(caCert)
    
    return &tls.Config{
        Certificates: []tls.Certificate{cert},
        ClientAuth:   tls.RequireAndVerifyClientCert,
        ClientCAs:    caCertPool,
        MinVersion:   tls.VersionTLS12,
        CipherSuites: []uint16{
            tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
            tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
        },
    }, nil
}
```

### PAN Redaction in Logs
```go
type LoggingSafeMessage struct {
    MTI            string            `json:"mti"`
    ProcessingCode string            `json:"processing_code"`
    Amount         string            `json:"amount"`
    STAN           string            `json:"stan"`
    ResponseCode   string            `json:"response_code,omitempty"`
    MaskedPAN      string            `json:"masked_pan,omitempty"`
    // Never log full PAN
}

func (iso *ISO8583Adapter) createLoggingSafeMessage(msg *iso8583.Message) *LoggingSafeMessage {
    pan := msg.Field(2).(string)
    
    return &LoggingSafeMessage{
        MTI:            msg.MTI(),
        ProcessingCode: msg.Field(3).(string),
        Amount:         msg.Field(4).(string),
        STAN:           msg.Field(11).(string),
        MaskedPAN:      maskPAN(pan),
    }
}

func maskPAN(pan string) string {
    if len(pan) < 10 {
        return "INVALID"
    }
    
    // Show first 6 and last 4 digits only
    return pan[:6] + strings.Repeat("*", len(pan)-10) + pan[len(pan)-4:]
}
```

## Testing & Validation

### Message Test Cases
```go
func TestISO8583MessageProcessing(t *testing.T) {
    testCases := []struct {
        name           string
        inputMessage   string  // Hex encoded ISO 8583
        expectedMTI    string
        expectedAmount int64
        expectedResult engine.DecisionType
    }{
        {
            name:           "Valid Purchase Request",
            inputMessage:   "01004238440128C08000000000000002161234567890123456001234567890120000000100000612345612345678901234567890123456789",
            expectedMTI:    "0100",
            expectedAmount: 10000,  // $100.00
            expectedResult: engine.APPROVE,
        },
        // Additional test cases
    }
    
    for _, tc := range testCases {
        t.Run(tc.name, func(t *testing.T) {
            msgBytes, _ := hex.DecodeString(tc.inputMessage)
            response, err := adapter.ProcessMessage(ctx, msgBytes)
            
            assert.NoError(t, err)
            assert.NotNil(t, response)
            
            // Parse response and validate
            respMsg, err := adapter.msgProcessor.Parse(response)
            assert.NoError(t, err)
            assert.Equal(t, "0110", respMsg.MTI())
        })
    }
}
```

### Load Testing
```go
func BenchmarkMessageProcessing(b *testing.B) {
    // Standard purchase message
    testMessage := buildTestMessage()
    
    b.ResetTimer()
    b.RunParallel(func(pb *testing.PB) {
        for pb.Next() {
            _, err := adapter.ProcessMessage(context.Background(), testMessage)
            if err != nil {
                b.Fatal(err)
            }
        }
    })
}
```