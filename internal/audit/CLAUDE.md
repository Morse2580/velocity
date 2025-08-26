# claude.md - Audit Trail (`/internal/audit`)

## Component Purpose
Tamper-evident decision logging using hash-chained events to Kafka/Redpanda. Ensures 100% decision auditability with **≤1ms p99 emission**.

## Architecture
```go
type AuditLogger interface {
    LogDecision(ctx context.Context, event *DecisionEvent) error
    GetHashChain() *HashChain
    ExportToParquet(ctx context.Context, startTime, endTime time.Time) error
}

type DecisionEvent struct {
    CorrelationID   string            `json:"correlation_id"`
    Timestamp       time.Time         `json:"timestamp"`
    Decision        DecisionType      `json:"decision"`
    ReasonCode      string            `json:"reason_code"`
    ProcessingTime  int64             `json:"processing_time_us"`
    StageMetrics    map[string]int64  `json:"stage_metrics"`
    
    // Hash chain fields
    PrevHash        string            `json:"prev_hash"`
    ThisHash        string            `json:"this_hash"`
    SequenceNum     int64             `json:"sequence_num"`
}
```

## Hash Chain Implementation

### Tamper-Evident Chain
```go
type HashChain struct {
    mu          sync.RWMutex
    lastHash    string
    sequenceNum int64
}

func (hc *HashChain) ComputeHash(event *DecisionEvent) string {
    hc.mu.Lock()
    defer hc.mu.Unlock()
    
    // Include previous hash to create chain
    data := fmt.Sprintf("%s|%s|%s|%s|%d|%s", 
        event.CorrelationID,
        event.Timestamp.Format(time.RFC3339Nano),
        event.Decision,
        event.ReasonCode,
        event.ProcessingTime,
        hc.lastHash)
    
    hash := sha256.Sum256([]byte(data))
    thisHash := hex.EncodeToString(hash[:])
    
    // Update chain state
    event.PrevHash = hc.lastHash
    event.ThisHash = thisHash
    event.SequenceNum = hc.sequenceNum + 1
    
    hc.lastHash = thisHash
    hc.sequenceNum++
    
    return thisHash
}
```

### Daily Anchoring
```go
// Anchor hash chain to external storage daily
func (al *AuditLogger) AnchorChain(ctx context.Context) error {
    anchor := &ChainAnchor{
        Date:         time.Now().UTC().Truncate(24 * time.Hour),
        LastHash:     al.hashChain.GetLastHash(),
        SequenceNum:  al.hashChain.GetSequenceNum(),
        EventCount:   al.dailyEventCount,
    }
    
    return al.postgres.StoreAnchor(ctx, anchor)
}
```

## Kafka Integration

### Producer Configuration
```yaml
kafka:
  brokers: ["localhost:9092"]  
  topic: "payment-decisions"
  producer:
    acks: "all"              # Wait for all replicas
    retries: 2147483647      # Retry indefinitely
    max.in.flight: 1         # Maintain order
    enable.idempotence: true # Exactly-once
    linger.ms: 0            # No batching for latency
    compression.type: "snappy"
```

### Async Emission
```go
func (al *AuditLogger) LogDecision(ctx context.Context, event *DecisionEvent) error {
    // Compute hash synchronously (fast)
    al.hashChain.ComputeHash(event)
    
    // Emit to Kafka asynchronously
    select {
    case al.eventChan <- event:
        return nil
    case <-ctx.Done():
        return ctx.Err()
    default:
        // Channel full - this is a problem
        return ErrAuditChannelFull
    }
}
```

## Cold Storage Export

### Parquet Export
```go
func (al *AuditLogger) ExportToParquet(ctx context.Context, date time.Time) error {
    events, err := al.fetchDayEvents(ctx, date)
    if err != nil {
        return err
    }
    
    filename := fmt.Sprintf("decisions-%s.parquet", date.Format("2006-01-02"))
    return al.writeParquetFile(filename, events)
}
```

### Export Schedule
- **Hourly:** Real-time Kafka retention (24 hours)
- **Daily:** Parquet export to MinIO/S3 (7 years retention)
- **Monthly:** Archive compression and integrity verification

## Compliance Features

### GDPR Support
- **Data minimization:** Only essential fields logged
- **Right to erasure:** Tombstone records, maintain chain integrity
- **Data portability:** Parquet format for easy export

### PCI Compliance  
- **No PAN storage:** Only tokenized references
- **Access logging:** All audit access logged
- **Encryption at rest:** Kafka encryption, MinIO/S3 server-side encryption

## Error Handling

### Circuit Breaker
```go
type AuditCircuitBreaker struct {
    maxFailures   int
    resetTimeout  time.Duration
    failureCount  int64
    lastFailTime  time.Time
    state        CircuitState
}

func (cb *AuditCircuitBreaker) Execute(fn func() error) error {
    if cb.shouldOpen() {
        return ErrCircuitOpen
    }
    
    err := fn()
    if err != nil {
        cb.recordFailure()
    } else {
        cb.recordSuccess()
    }
    
    return err
}
```

### Fallback Strategy
- **Local buffer:** Queue events locally if Kafka unavailable
- **Disk spill:** Write to local disk if memory buffer full  
- **Alert on failure:** Immediate notification if audit fails
- **Never drop:** Prefer service degradation over audit loss