# claude.md

## Project Overview

**Real-Time Payments Decision Engine (v1)** - Ultra-fast payment authorization decisions within **≤30ms p99 latency**.

**Goal:** Drop-in component returning APPROVE/DECLINE/REVIEW using rules + tiny ML + hot state, with idempotency, tamper-evident audit, and stage-level observability.

**Primary Buyers:** Issuer banks, PSPs/acquirers, mobile-money operators, payment rails

**Deployment:** On-prem, colo, or cloud-adjacent (same AZ only) - proximity critical for latency

## Tech Stack

- **Language:** Go 1.22 (engine/adapters), Python 3.12 (ML training)
- **State:** Pebble KV (embedded, NVMe-backed)
- **ML:** onnxruntime-go (in-process inference)  
- **Messages:** ISO 8583 (moov-io), gRPC/REST
- **Audit:** Kafka/Redpanda (hash-chained events)
- **Security:** Vault Transit + HSM, mTLS everywhere
- **Deploy:** Kubernetes + Helm
- **Observability:** Prometheus + Grafana + OpenTelemetry + Loki

## SLOs (Contractual)
- **Latency:** p99 ≤30ms internal (timed per stage)
- **Availability:** 99.99% decision service uptime  
- **Correctness:** Exactly-once decisions, idempotent retries
- **Audit:** 100% logged with tamper-evident hash chain

## Repository Structure
```
/
├── claude.md                           # 🎯 Main project foundation
├── cmd/
│   ├── engine/
│   │   └── claude.md                   # 🚀 Decision engine service
│   ├── adapter-iso8583/
│   │   └── claude.md                   # 💳 ISO 8583 card processing
│   └── adapter-http/
│       └── claude.md                   # 🌐 REST/gRPC API adapter
├── internal/
│   ├── engine/
│   │   └── claude.md                   # ⚡ Core decision pipeline
│   ├── rules/
│   │   └── claude.md                   # 📋 Rules engine & YAML processing
│   ├── state/
│   │   └── claude.md                   # 💾 Pebble KV & velocity tracking
│   ├── ml/
│   │   └── claude.md                   # 🤖 ONNX ML inference
│   ├── audit/
│   │   └── claude.md                   # 📝 Kafka audit & hash chains
│   ├── token/
│   │   └── claude.md                   # 🔐 Vault/HSM tokenization
│   └── observ/
│       └── claude.md                   # 📊 Metrics & observability
├── deploy/
│   └── claude.md                       # ☸️ Helm charts & deployment
├── scripts/
│   └── claude.md                       # 🧪 Testing & load generation
├── ml-training/
│   └── claude.md                       # 🎓 Model training pipeline
└── observability/
    └── claude.md                       # 📈 Dashboards & alerting
```

## Performance Budget (Stage-Level)
- Rules evaluation: ≤0.5ms p99
- State lookup: ≤100µs p99
- ML inference: ≤3ms p99  
- Audit emit: ≤1ms p99
- Adapters: ≤5ms p99 (HTTP), ≤2ms (ISO parsing)

## Development Standards
- **Hot Path Rule:** No network I/O in engine.Decide()
- **Memory Conscious:** Feature vectors ≤64, buffer reuse
- **Observability:** Every stage timed, reason codes mandatory
- **Security:** PAN only in adapters, structured logging with redaction

## Deployment Profiles
- **onprem.yaml:** Same rack/L2, strict egress, NVMe mounts
- **colo.yaml:** Private cross-connect, RTT ≤1ms, 3-node quorum  
- **cloud-adjacent.yaml:** Same VPC/AZ only, no Internet hot path

## API Contracts
```protobuf
message AuthRequest {
  string correlation_id = 1;      // Idempotency key
  string pan_token = 2;           // Tokenized PAN (never raw)
  int64 amount_cents = 3;
  string currency_code = 4;
  string merchant_id = 5;
  string mcc = 6;
  GeoLocation location = 7;
}

message DecisionResponse {
  string correlation_id = 1;
  DecisionType decision = 2;      // APPROVE | DECLINE | REVIEW
  string reason_code = 3;         // Always present for DECLINE/REVIEW
  int64 processing_time_us = 4;
  StageMetrics metrics = 5;       // Stage-level timing breakdown
}
```

## Reason Code Taxonomy
- **Rules (R001-R999):** R001_VELOCITY_EXCEEDED, R002_AMOUNT_LIMIT, R003_GEO_RESTRICTION
- **ML (M001-M999):** M201_ML_HIGH_RISK, M202_ML_REVIEW_QUEUE
- **System (S001-S999):** S001_SYSTEM_ERROR, S002_TIMEOUT

## Go-Live Checklist
- [ ] Placement verified (same rack/segment, RTT ≤1.5ms)
- [ ] p99 SLO proven at target TPS with stage breakdown
- [ ] Fail-open path tested and documented
- [ ] Security posture validated (TLS/mTLS, zero PAN leakage)
- [ ] Dashboards active with alerts configured
- [ ] Runbooks delivered and acceptance tests passed