# claude.md - Observability & Monitoring (`/observability`)

## Component Purpose
Comprehensive monitoring, alerting, and observability for the payment decision engine. Ensures SLO compliance and operational visibility.

## Dashboard Collection

### Executive Dashboard
```json
{
  "dashboard": {
    "title": "Payment Decision Engine - Executive View",
    "panels": [
      {
        "title": "SLO Compliance",
        "type": "stat",
        "targets": [
          {
            "expr": "histogram_quantile(0.99, engine_request_duration_seconds) * 1000",
            "legendFormat": "p99 Latency (ms)"
          },
          {
            "expr": "rate(engine_requests_total[5m]) * 60",
            "legendFormat": "Requests/min"
          }
        ],
        "thresholds": [
          {"color": "green", "value": 0},
          {"color": "yellow", "value": 25},
          {"color": "red", "value": 30}
        ]
      },
      {
        "title": "Decision Distribution",
        "type": "piechart", 
        "targets": [
          {
            "expr": "increase(engine_decisions_total[1h])",
            "legendFormat": "{{decision}}"
          }
        ]
      },
      {
        "title": "Error Budget Burn Rate",
        "type": "graph",
        "targets": [
          {
            "expr": "rate(engine_errors_total[1h]) / rate(engine_requests_total[1h])",
            "legendFormat": "Error Rate"
          }
        ],
        "alert": {
          "conditions": [
            {
              "query": {"queryType": "A", "refId": "A"},
              "reducer": {"type": "last", "params": []},
              "evaluator": {"params": [0.01], "type": "gt"}
            }
          ]
        }
      }
    ]
  }
}
```

### Technical Deep-Dive Dashboard
```json
{
  "dashboard": {
    "title": "Payment Decision Engine - Technical Details",
    "panels": [
      {
        "title": "Stage-Level Latency Breakdown",
        "type": "graph",
        "targets": [
          {
            "expr": "histogram_quantile(0.99, engine_stage_duration_seconds{stage=\"rules\"}) * 1000",
            "legendFormat": "Rules p99"
          },
          {
            "expr": "histogram_quantile(0.99, engine_stage_duration_seconds{stage=\"state\"}) * 1000", 
            "legendFormat": "State p99"
          },
          {
            "expr": "histogram_quantile(0.99, engine_stage_duration_seconds{stage=\"ml\"}) * 1000",
            "legendFormat": "ML p99"
          },
          {
            "expr": "histogram_quantile(0.99, engine_stage_duration_seconds{stage=\"audit\"}) * 1000",
            "legendFormat": "Audit p99"
          }
        ],
        "yAxes": [{"label": "Latency (ms)", "max": 5}]
      },
      {
        "title": "Pebble Performance",
        "type": "graph",
        "targets": [
          {
            "expr": "pebble_read_latency_p99_microseconds",
            "legendFormat": "Read p99 (μs)"
          },
          {
            "expr": "pebble_write_latency_p99_microseconds", 
            "legendFormat": "Write p99 (μs)"
          },
          {
            "expr": "pebble_compaction_duration_seconds",
            "legendFormat": "Compaction (s)"
          }
        ]
      }
    ]
  }
}
```

### Infrastructure Dashboard
```json
{
  "dashboard": {
    "title": "Payment Decision Engine - Infrastructure",
    "panels": [
      {
        "title": "NVMe Utilization",
        "type": "graph",
        "targets": [
          {
            "expr": "node_filesystem_avail_bytes{mountpoint=\"/mnt/nvme\"} / node_filesystem_size_bytes * 100",
            "legendFormat": "Available Space %"
          },
          {
            "expr": "rate(node_disk_io_time_seconds_total[5m]) * 100",
            "legendFormat": "IO Utilization %"
          }
        ]
      },
      {
        "title": "Kafka/Redpanda Health",
        "type": "table",
        "targets": [
          {
            "expr": "kafka_brokers",
            "legendFormat": "Brokers Online"
          },
          {
            "expr": "kafka_topic_partitions{topic=\"payment-decisions\"}",
            "legendFormat": "Topic Partitions"
          },
          {
            "expr": "kafka_consumer_lag{group=\"audit-processor\"}",
            "legendFormat": "Consumer Lag"
          }
        ]
      }
    ]
  }
}
```

## Alerting Rules

### Critical SLO Alerts
```yaml
# /observability/alerts/slo-alerts.yml
groups:
  - name: payment-engine-slo
    rules:
      - alert: LatencySLOBreach
        expr: histogram_quantile(0.99, engine_request_duration_seconds) > 0.030
        for: 1m
        labels:
          severity: critical
          component: decision-engine
        annotations:
          summary: "Payment engine p99 latency exceeds 30ms SLO"
          description: "p99 latency is {{ $value }}s, above 30ms SLO threshold"
          runbook_url: "https://wiki.company.com/runbooks/payments/latency-slo-breach"
          
      - alert: AvailabilitySLOBreach
        expr: rate(engine_errors_total[5m]) / rate(engine_requests_total[5m]) > 0.01
        for: 2m
        labels:
          severity: critical
          component: decision-engine
        annotations:
          summary: "Payment engine error rate above 1%"
          description: "Error rate is {{ $value | humanizePercentage }}, above 1% SLO"
          
      - alert: ErrorBudgetBurnRateHigh
        expr: |
          (
            rate(engine_errors_total[1h]) / rate(engine_requests_total[1h]) > 0.01
          ) and (
            rate(engine_errors_total[5m]) / rate(engine_requests_total[5m]) > 0.01
          )
        for: 2m
        labels:
          severity: warning
          component: decision-engine  
        annotations:
          summary: "Error budget burning too fast"
          description: "At current error rate, monthly error budget will be exhausted"
```

### Component Health Alerts
```yaml
  - name: payment-engine-health
    rules:
      - alert: PebbleCompactionStall
        expr: pebble_compaction_duration_seconds > 10
        for: 1m
        labels:
          severity: warning
          component: state-storage
        annotations:
          summary: "Pebble compaction taking too long"
          description: "Compaction duration {{ $value }}s may impact read performance"
          
      - alert: MLModelUnavailable
        expr: ml_circuit_breaker_state == 1
        for: 30s
        labels:
          severity: warning
          component: ml-inference
        annotations:
          summary: "ML model circuit breaker open"
          description: "ML inference unavailable, falling back to rules-only decisions"
          
      - alert: AuditLagTooHigh
        expr: kafka_consumer_lag{group="audit-processor"} > 1000
        for: 5m
        labels:
          severity: warning
          component: audit-trail
        annotations:
          summary: "Audit processing falling behind"
          description: "Audit consumer lag is {{ $value }} messages"
```

### Security & Compliance Alerts
```yaml
  - name: payment-engine-security
    rules:
      - alert: PANDetectedInLogs
        expr: increase(log_pan_detection_total[1m]) > 0
        for: 0m
        labels:
          severity: critical
          component: security
        annotations:
          summary: "PAN detected in application logs"
          description: "{{ $value }} PAN occurrences detected - IMMEDIATE ACTION REQUIRED"
          
      - alert: HashChainIntegrityFailure
        expr: increase(audit_hash_chain_errors_total[5m]) > 0
        for: 0m
        labels:
          severity: critical
          component: audit-trail
        annotations:
          summary: "Audit hash chain integrity failure"
          description: "Hash chain validation failed - audit trail compromised"
          
      - alert: VaultConnectionFailure
        expr: vault_connection_failures_total > 0
        for: 1m
        labels:
          severity: critical
          component: tokenization
        annotations:
          summary: "Vault connection failure"
          description: "Cannot connect to Vault for PAN tokenization"
```

## Custom Metrics

### Business Metrics
```go
// /internal/observ/business_metrics.go
var (
    DecisionCounter = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "engine_decisions_total",
            Help: "Total number of decisions made by type and reason",
        },
        []string{"decision", "reason_code", "channel"},
    )
    
    RevenueImpact = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "engine_revenue_impact_cents",
            Help: "Revenue impact of decisions (approved transactions)",
        },
        []string{"decision", "currency"},
    )
    
    FraudPrevented = prometheus.NewCounter(
        prometheus.CounterOpts{
            Name: "engine_fraud_prevented_cents",
            Help: "Estimated fraud prevented by declined transactions",
        },
    )
)
```

### Technical Metrics
```go
var (
    StageLatency = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "engine_stage_duration_seconds",
            Help:    "Time spent in each decision stage",
            Buckets: []float64{0.0001, 0.0005, 0.001, 0.005, 0.01, 0.03, 0.1},
        },
        []string{"stage"},
    )
    
    IdempotencyHits = prometheus.NewCounter(
        prometheus.CounterOpts{
            Name: "engine_idempotency_hits_total", 
            Help: "Number of duplicate requests served from cache",
        },
    )
    
    StateOperations = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "pebble_operation_duration_seconds",
            Help:    "Pebble database operation latency",
            Buckets: []float64{0.00001, 0.00005, 0.0001, 0.0005, 0.001, 0.005, 0.01},
        },
        []string{"operation"},
    )
)
```

## Log Aggregation & Analysis

### Structured Logging Format
```go
// /internal/observ/logging.go
type DecisionLogEntry struct {
    Timestamp     time.Time `json:"timestamp"`
    CorrelationID string    `json:"correlation_id"`
    Level         string    `json:"level"`
    Component     string    `json:"component"`
    Decision      string    `json:"decision,omitempty"`
    ReasonCode    string    `json:"reason_code,omitempty"`
    LatencyMS     int64     `json:"latency_ms,omitempty"`
    StageMetrics  map[string]int64 `json:"stage_metrics,omitempty"`
    Error         string    `json:"error,omitempty"`
    // NOTE: Never log PAN or sensitive data
}

func LogDecision(correlationID string, decision DecisionType, reasonCode string, latency time.Duration, stageMetrics map[string]time.Duration) {
    metrics := make(map[string]int64)
    for stage, duration := range stageMetrics {
        metrics[stage] = duration.Nanoseconds() / 1000000  // Convert to ms
    }
    
    entry := DecisionLogEntry{
        Timestamp:     time.Now().UTC(),
        CorrelationID: correlationID,
        Level:         "INFO",
        Component:     "decision-engine",
        Decision:      decision.String(),
        ReasonCode:    reasonCode,
        LatencyMS:     latency.Nanoseconds() / 1000000,
        StageMetrics:  metrics,
    }
    
    logrus.WithFields(logrus.Fields(entry)).Info("Decision completed")
}
```

### Log Analysis Queries
```javascript
// Loki queries for common investigations

// Find high-latency decisions
{component="decision-engine"} | json | latency_ms > 25

// Investigate specific reason codes
{component="decision-engine"} | json | reason_code="R001_VELOCITY_EXCEEDED"

// Track decisions for specific merchant
{component="decision-engine"} | json | line_format "{{.correlation_id}}: {{.decision}} ({{.reason_code}})" 

// Detect error patterns
{component="decision-engine", level="ERROR"} | json | line_format "{{.timestamp}}: {{.error}}"
```

## Operational Runbooks

### Runbook: Latency SLO Breach
```markdown
## Incident: Payment Engine Latency SLO Breach

### Immediate Actions (< 5 minutes)
1. **Verify alert accuracy**
   - Check Grafana dashboard: current p99 latency  
   - Confirm sustained breach (not transient spike)

2. **Check stage-level breakdown**
   - Which stage is contributing most to latency?
   - Rules: Check active rule count, complex predicates
   - State: Check Pebble compaction, NVMe utilization  
   - ML: Check model availability, inference times
   - Audit: Check Kafka producer lag

3. **Immediate mitigation**
   - If ML stage: Enable circuit breaker, rules-only mode
   - If state issues: Restart compaction, check disk space
   - If rules issues: Disable complex/slow rules temporarily

### Investigation (< 15 minutes)  
4. **Traffic analysis**
   - Unusual traffic patterns or volume spikes?
   - New merchants or transaction types?
   - Geographic distribution changes?

5. **Infrastructure health**
   - CPU/memory utilization across pods
   - Network latency to dependencies (Vault, Kafka)
   - Node-level resource constraints

### Resolution
6. **Root cause remediation**
   - Scale horizontally if traffic spike
   - Optimize slow rules or ML models
   - Address infrastructure bottlenecks

7. **Verification**
   - Monitor p99 latency returns to < 30ms
   - Verify no other SLOs impacted
   - Update postmortem document
```

### Runbook: Hash Chain Integrity Failure
```markdown
## Incident: Audit Hash Chain Integrity Failure

### Immediate Actions (< 2 minutes)
1. **Stop processing** - Prevent further chain corruption
2. **Alert compliance team** - Critical audit trail issue
3. **Preserve evidence** - Snapshot current state

### Investigation (< 30 minutes)
4. **Identify break point** - Where did chain integrity fail?
5. **Check for data corruption** - Validate Kafka messages
6. **Review recent changes** - Code deploys, config changes

### Recovery
7. **Restore from backup** - Use last known good anchor
8. **Rebuild chain** - Reprocess events from backup
9. **Verify integrity** - Run full chain validation
10. **Resume processing** - Only after verification complete
```

## Performance Baseline & Benchmarks

### SLO Tracking
```yaml
# Expected performance baselines
slos:
  latency:
    p50: 5ms
    p95: 15ms  
    p99: 30ms
    p99.9: 50ms
    
  throughput:
    target: 1000 TPS
    maximum: 5000 TPS
    
  availability:
    target: 99.99%
    error_budget: 0.01%
    
  components:
    rules_p99: 0.5ms
    state_p99: 0.1ms
    ml_p99: 3ms
    audit_p99: 1ms
```

### Capacity Planning
```yaml
# Resource scaling guidelines
scaling:
  cpu_threshold: 70%
  memory_threshold: 80%
  
  scale_out_triggers:
    - p99_latency > 25ms for 2m
    - cpu_utilization > 70% for 5m
    - request_rate > 800 TPS for 1m
    
  scale_in_triggers:
    - p99_latency < 15ms for 10m
    - cpu_utilization < 40% for 15m
    - request_rate < 200 TPS for 10m
```