# claude.md - Deployment & Infrastructure (`/deploy`)

## Component Purpose
Production-ready Kubernetes deployment with Helm charts supporting three profiles: **on-prem**, **colo**, and **cloud-adjacent**.

## Deployment Profiles

### Profile Selection Matrix
| Profile | Use Case | Network | Latency Target | Security Model |
|---------|----------|---------|----------------|----------------|
| **onprem.yaml** | Same DC/rack as gateway | L2/private | ≤0.5ms RTT | Air-gapped |
| **colo.yaml** | Cross-connect to client | Private fiber | ≤1ms RTT | VPN/firewall |
| **cloud-adjacent.yaml** | Same VPC/AZ only | Cloud native | ≤1.5ms RTT | Cloud security |

### On-Premise Configuration
```yaml
# /deploy/profiles/onprem.yaml
deployment:
  nodeSelector:
    node-type: "compute-intensive"
    storage-type: "nvme"
  
  resources:
    engine:
      cpu: "8000m"        # 8 cores, CPU pinning
      memory: "32Gi"
      storage: "1Ti"      # NVMe local storage
    
  network:
    policy: "strict-egress"  # Only essential outbound
    mTLS: true
    certificates: "internal-ca"
  
  storage:
    pebble:
      path: "/mnt/nvme/pebble"
      size: "500Gi"
```

## Helm Chart Structure

### Chart Dependencies
```yaml
# /deploy/helm/decision-engine/Chart.yaml
dependencies:
  - name: redpanda
    version: "5.0.0"
    repository: "https://charts.redpanda.com"
    condition: redpanda.enabled
    
  - name: postgresql  
    version: "12.0.0"
    repository: "https://charts.bitnami.com/bitnami"
    condition: postgresql.enabled
    
  - name: prometheus
    version: "15.0.0" 
    repository: "https://prometheus-community.github.io/helm-charts"
    condition: monitoring.prometheus.enabled
```

### Core Components
```yaml
# /deploy/helm/decision-engine/values.yaml
engine:
  replicaCount: 2
  image:
    repository: "payments/decision-engine"
    tag: "v1.0.0"
  
  config:
    slo:
      latency_p99_ms: 30
      availability_target: 99.99
    
    stages:
      rules:
        timeout_ms: 1
      state:  
        timeout_ms: 1
      ml:
        timeout_ms: 5
      audit:
        timeout_ms: 2

adapters:
  iso8583:
    enabled: true
    port: 8583
    tls:
      enabled: true
      cert: "iso8583-tls"
  
  http:
    enabled: true
    port: 8080
    cors:
      enabled: false  # Production should disable
```

## Resource Sizing

### Compute Requirements
```yaml
# Baseline sizing for 1000 TPS
resources:
  engine:
    requests:
      cpu: "4000m"      # 4 cores minimum
      memory: "16Gi"    # 16GB base + cache
    limits:
      cpu: "8000m"      # 8 cores maximum  
      memory: "32Gi"    # 32GB limit
      
  adapters:
    requests:
      cpu: "2000m"      # 2 cores per adapter
      memory: "4Gi"     # 4GB per adapter
      
  redpanda:
    requests:
      cpu: "2000m"      # 2 cores for broker
      memory: "8Gi"     # 8GB for broker
    storage: "1Ti"      # 1TB NVMe for logs
```

### Auto-scaling Configuration
```yaml
hpa:
  enabled: true
  minReplicas: 2
  maxReplicas: 10
  targetCPU: 70
  targetMemory: 80
  
  # Custom metrics scaling
  customMetrics:
    - type: "Pods"
      pods:
        metric:
          name: "decision_latency_p99_seconds"
        target:
          type: "AverageValue" 
          averageValue: "0.025"  # Scale if p99 > 25ms
```

## Security Configuration

### Network Policies
```yaml
# Strict ingress/egress rules
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: decision-engine-netpol
spec:
  podSelector:
    matchLabels:
      app: decision-engine
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - podSelector:
        matchLabels:
          app: adapter-iso8583
    - podSelector:
        matchLabels:
          app: adapter-http
  egress:
  - to:
    - podSelector:
        matchLabels:
          app: redpanda
  - to:
    - namespaceSelector:
        matchLabels:
          name: vault-system
```

### Certificate Management
```yaml
certificates:
  ca: "internal-ca"
  engine:
    secretName: "engine-tls"
    dnsNames: 
      - "decision-engine.payments.svc.cluster.local"
  adapters:
    secretName: "adapters-tls"
    dnsNames:
      - "iso8583-adapter.payments.svc.cluster.local"
      - "http-adapter.payments.svc.cluster.local"
```

## Monitoring Integration

### ServiceMonitor Configuration
```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: decision-engine
spec:
  selector:
    matchLabels:
      app: decision-engine
  endpoints:
  - port: metrics
    interval: 15s
    path: /metrics
    scrapeTimeout: 10s
```

### Alert Rules
```yaml
# /deploy/helm/decision-engine/templates/alerts.yaml
groups:
  - name: decision-engine
    rules:
      - alert: LatencySLOBreach
        expr: histogram_quantile(0.99, engine_request_duration_seconds) > 0.030
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "Decision engine p99 latency exceeds 30ms SLO"
          
      - alert: ErrorRateTooHigh  
        expr: rate(engine_errors_total[5m]) > 0.01
        for: 2m
        labels:
          severity: warning
        annotations:
          summary: "Decision engine error rate above 1%"
```

## Environment Management

### Promotion Pipeline
```bash
# Development
helm upgrade --install decision-engine-dev ./deploy/helm/decision-engine \
  -f deploy/profiles/dev.yaml \
  --namespace payments-dev

# Staging  
helm upgrade --install decision-engine-staging ./deploy/helm/decision-engine \
  -f deploy/profiles/staging.yaml \
  --namespace payments-staging

# Production
helm upgrade --install decision-engine-prod ./deploy/helm/decision-engine \
  -f deploy/profiles/production.yaml \
  --namespace payments-prod
```

### Configuration Management
- **Sealed Secrets:** Encrypt sensitive values at rest
- **ConfigMaps:** Environment-specific configuration  
- **Vault Integration:** Runtime secret injection
- **GitOps:** ArgoCD/Flux for deployment automation

## Disaster Recovery

### Backup Strategy
```yaml
backup:
  pebble:
    enabled: true
    schedule: "0 2 * * *"  # Daily at 2 AM
    retention: "30d"
    destination: "s3://payments-backup/pebble/"
    
  postgres:
    enabled: true  
    schedule: "0 1 * * *"  # Daily at 1 AM
    retention: "90d"
    destination: "s3://payments-backup/postgres/"
```

### Restore Procedures
1. **State Restore:** Pebble snapshot restoration from S3
2. **Audit Restore:** Postgres anchor restoration
3. **Hash Chain Verification:** Validate chain integrity post-restore
4. **Smoke Tests:** Verify all components functional