# claude.md - Hot State Management (`/internal/state`)

## Component Purpose
Ultra-fast account state storage using Pebble KV. Provides transaction history, velocity tracking, and contextual data with **≤100µs p99 operations**.

## Architecture
```go
type StateManager interface {
    GetAccountState(ctx context.Context, panToken string) (*AccountState, error)
    UpdateAccountState(ctx context.Context, panToken string, txn *Transaction) error
    GetVelocityWindows(ctx context.Context, panToken string) (*VelocityData, error)
    Cleanup(ctx context.Context) error  // TTL sweeper
}

type AccountState struct {
    PanToken        string              `json:"pan_token"`
    LastTxnTime     time.Time           `json:"last_txn_time"`
    LastAmount      int64               `json:"last_amount"`
    LastLocation    *GeoLocation        `json:"last_location"`
    VelocityWindows map[string]*Window  `json:"velocity_windows"`
}
```

## Key Design Patterns

### Time-Window Bucketing
```go
// Key patterns for different time windows
// acct:{token}:30s:{epoch_bucket}  -> velocity data
// acct:{token}:5m:{epoch_bucket}   -> velocity data  
// acct:{token}:1h:{epoch_bucket}   -> velocity data
// acct:{token}:24h:{epoch_bucket}  -> velocity data

type VelocityWindow struct {
    TxnCount       int64       `json:"txn_count"`
    AmountSum      int64       `json:"amount_sum"`
    UniqueLocations int        `json:"unique_locations"`
    UniqueMerchants int        `json:"unique_merchants"`
    FirstTxnTime   time.Time   `json:"first_txn_time"`
    LastTxnTime    time.Time   `json:"last_txn_time"`
}
```

### Pebble Configuration
```go
// Optimized for fast reads, acceptable write amplification
pebbleOptions := &pebble.Options{
    Cache:                    cache,           // 256MB-1GB cache
    MemTableSize:             64 << 20,       // 64MB memtable
    MaxConcurrentCompactions: 4,              // Background compaction
    L0CompactionThreshold:    2,              // Fast L0->L1
    L0StopWritesThreshold:    4,              // Backpressure
    MaxOpenFiles:             1000,           // File handle limit
}
```

## Performance Optimization

### Batch Operations
```go
// Batch updates for multiple windows
func (s *StateManager) BatchUpdateVelocity(panToken string, txn *Transaction) error {
    batch := s.db.NewBatch()
    defer batch.Close()
    
    // Update all time windows in single batch
    for _, window := range []string{"30s", "5m", "1h", "24h"} {
        key := fmt.Sprintf("acct:%s:%s:%d", panToken, window, getEpochBucket(window))
        // ... update logic
        batch.Set([]byte(key), value, nil)
    }
    
    return batch.Commit(pebble.Sync)
}
```

### Memory Management
- **Buffer pools:** Reuse byte buffers for serialization
- **Key prefixing:** Efficient range scans and cleanup
- **Compression:** Snappy compression for stored values
- **TTL implementation:** Background goroutine for expired key cleanup

## Data Retention & TTL

### TTL Strategy
- **30s windows:** Keep for 5 minutes  
- **5m windows:** Keep for 2 hours
- **1h windows:** Keep for 48 hours
- **24h windows:** Keep for 30 days
- **Account metadata:** Keep for 90 days

### Cleanup Process
```go
func (s *StateManager) runTTLSweeper(ctx context.Context) {
    ticker := time.NewTicker(5 * time.Minute)
    defer ticker.Stop()
    
    for {
        select {
        case <-ticker.C:
            s.cleanupExpiredKeys(ctx)
        case <-ctx.Done():
            return
        }
    }
}
```

## Monitoring & Health

### Key Metrics
- **Operation latency:** get/set/batch operations
- **Key distribution:** Account activity patterns  
- **Storage size:** Total DB size, compaction frequency
- **TTL effectiveness:** Keys cleaned vs keys created

### Health Checks
- **Read/write test:** Simple get/set with known key
- **Compaction health:** L0 file count, write stalls
- **Disk utilization:** Available space on NVMe mount