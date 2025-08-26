# claude.md - Testing & Automation Scripts (`/scripts`)

## Component Purpose
Comprehensive testing suite including load generation, acceptance testing, and operational automation for the payment decision engine.

## Script Inventory

### Load Testing
- **`loadgen.go`** - Closed-loop load generator with realistic traffic patterns
- **`iso8583-loadgen.go`** - ISO 8583 specific load testing
- **`latency-harness.go`** - SLO validation and latency measurement

### Acceptance Testing  
- **`acceptance-suite.sh`** - Complete acceptance test automation
- **`network-probe.sh`** - RTT and jitter validation
- **`security-scan.sh`** - PCI compliance verification

### Operational Tools
- **`health-check.sh`** - Service health validation
- **`failover-drill.sh`** - Disaster recovery testing
- **`audit-verify.go`** - Hash chain integrity checking

## Load Generation

### Realistic Traffic Patterns
```go
// /scripts/loadgen/generator.go
type TrafficPattern struct {
    TPS                 int           `yaml:"tps"`
    DurationMinutes     int           `yaml:"duration_minutes"`
    ApprovalRate        float64       `yaml:"approval_rate"`        // 0.85
    GeographicDistrib   []GeoWeight   `yaml:"geographic_distrib"`
    MerchantCategories  []MCCWeight   `yaml:"merchant_categories"`
    AmountDistribution  []AmountBand  `yaml:"amount_distribution"`
}

type LoadGenerator struct {
    httpClient     *http.Client
    iso8583Client  *iso8583.Client
    metrics       *LoadMetrics
    stopCh        chan struct{}
}

func (lg *LoadGenerator) RunLoad(pattern *TrafficPattern) error {
    ticker := time.NewTicker(time.Second / time.Duration(pattern.TPS))
    defer ticker.Stop()
    
    for {
        select {
        case <-ticker.C:
            go lg.sendTransaction()
        case <-lg.stopCh:
            return nil
        }
    }
}
```

### SLO Validation
```go
// Real-time latency tracking
type LatencyTracker struct {
    mu          sync.RWMutex
    measurements []time.Duration
    startTime   time.Time
}

func (lt *LatencyTracker) RecordLatency(duration time.Duration) {
    lt.mu.Lock()
    defer lt.mu.Unlock()
    lt.measurements = append(lt.measurements, duration)
    
    // Alert if p99 exceeds SLO
    if len(lt.measurements)%1000 == 0 {
        p99 := lt.calculateP99()
        if p99 > 30*time.Millisecond {
            log.Warn("SLO breach detected", "p99_ms", p99.Milliseconds())
        }
    }
}
```

## Acceptance Test Suite

### 5-Point Validation
```bash
#!/bin/bash
# /scripts/acceptance-suite.sh

set -euo pipefail

ENVIRONMENT=${1:-"staging"}
TPS_TARGET=${2:-"100"}

echo "🚀 Running acceptance tests for $ENVIRONMENT at ${TPS_TARGET} TPS"

# 1. Network Probe (RTT < 1.5ms)
echo "📡 Testing network latency..."
./network-probe.sh $ENVIRONMENT || exit 1

# 2. Hot-path Load Test (p99 < 30ms) 
echo "⚡ Running load test..."
./loadgen --environment $ENVIRONMENT --tps $TPS_TARGET --duration 10m || exit 1

# 3. HSM/Vault Check (0 PAN leakage)
echo "🔐 Validating tokenization..."
./security-scan.sh $ENVIRONMENT || exit 1

# 4. Bypass Drill (fail-open behavior)
echo "🔄 Testing bypass behavior..."
./failover-drill.sh $ENVIRONMENT || exit 1

# 5. Audit Integrity (hash chain unbroken)  
echo "📝 Verifying audit trail..."
./audit-verify $ENVIRONMENT || exit 1

echo "✅ All acceptance tests passed!"
```

### Network Validation
```bash
#!/bin/bash
# /scripts/network-probe.sh

ENVIRONMENT=$1
ENGINE_HOST=$(kubectl get svc decision-engine -n payments-$ENVIRONMENT -o jsonpath='{.status.loadBalancer.ingress[0].ip}')

echo "Testing RTT to $ENGINE_HOST..."

# Measure RTT over 100 samples
RTT_SAMPLES=$(ping -c 100 -i 0.01 $ENGINE_HOST | grep 'min/avg/max' | cut -d'/' -f4)
RTT_P99=$(echo $RTT_SAMPLES | awk '{print $3}')

if (( $(echo "$RTT_P99 > 1.5" | bc -l) )); then
    echo "❌ RTT p99 ${RTT_P99}ms exceeds 1.5ms requirement"
    exit 1
else
    echo "✅ RTT p99 ${RTT_P99}ms within requirements"
fi
```

## ISO 8583 Testing

### Message Generation
```go
// /scripts/iso8583-loadgen/generator.go
type ISO8583Generator struct {
    client *iso8583.Client
    msgBuilder *iso8583.MessageBuilder
}

func (g *ISO8583Generator) GenerateAuthRequest() (*iso8583.Message, error) {
    msg := iso8583.NewMessage(iso8583.Spec87)
    
    // Set MTI (0100 = Authorization Request)
    msg.MTI("0100")
    
    // Primary Account Number (Field 2) - use test range
    msg.Field(2, g.generateTestPAN())
    
    // Processing Code (Field 3) - 000000 for purchase  
    msg.Field(3, "000000")
    
    // Amount (Field 4) - random realistic amount
    amount := g.generateRandomAmount()
    msg.Field(4, fmt.Sprintf("%012d", amount))
    
    // Transmission Date/Time (Field 7)
    msg.Field(7, time.Now().Format("0102150405"))
    
    // System Trace Audit Number (Field 11)
    msg.Field(11, fmt.Sprintf("%06d", g.getNextSTAN()))
    
    // Additional fields...
    msg.Field(18, "5999")  // MCC
    msg.Field(22, "012")   // POS Entry Mode
    msg.Field(25, "00")    // POS Condition Code
    msg.Field(41, "12345678") // Card Acceptor Terminal ID
    msg.Field(42, "123456789012345") // Card Acceptor ID
    msg.Field(49, "840")   // Currency Code (USD)
    
    return msg, nil
}
```

### Response Validation
```go
func (g *ISO8583Generator) ValidateResponse(req, resp *iso8583.Message) error {
    // Check MTI (should be 0110)
    if resp.MTI() != "0110" {
        return fmt.Errorf("invalid MTI: expected 0110, got %s", resp.MTI())
    }
    
    // Validate echo fields match
    if req.Field(11) != resp.Field(11) {
        return fmt.Errorf("STAN mismatch: req=%s, resp=%s", req.Field(11), resp.Field(11))
    }
    
    // Check response code (Field 39)
    responseCode := resp.Field(39)
    if responseCode == "" {
        return fmt.Errorf("missing response code in field 39")
    }
    
    return nil
}
```

## Performance Testing

### Sustained Load Testing
```go
// /scripts/performance/sustained-load.go
type PerformanceTest struct {
    duration    time.Duration
    targetTPS   int
    clients     []*LoadClient
    metrics     *PerformanceMetrics
}

func (pt *PerformanceTest) RunSustainedLoad() *TestResults {
    start := time.Now()
    
    // Distribute load across clients
    tpsPerClient := pt.targetTPS / len(pt.clients)
    
    var wg sync.WaitGroup
    for _, client := range pt.clients {
        wg.Add(1)
        go func(c *LoadClient) {
            defer wg.Done()
            c.RunConstantLoad(tpsPerClient, pt.duration)
        }(client)
    }
    
    wg.Wait()
    
    return &TestResults{
        Duration:     time.Since(start),
        TotalRequests: pt.metrics.TotalRequests(),
        P99Latency:   pt.metrics.P99(),
        ErrorRate:    pt.metrics.ErrorRate(),
        ThroughputTPS: pt.metrics.AverageTPS(),
    }
}
```

### Chaos Testing
```bash
#!/bin/bash
# /scripts/chaos/kill-engine-pod.sh

# Kill random engine pod during load test
ENGINE_PODS=$(kubectl get pods -n payments-staging -l app=decision-engine -o name)
RANDOM_POD=$(echo "$ENGINE_PODS" | shuf -n 1)

echo "🔥 Killing pod $RANDOM_POD during load test..."
kubectl delete $RANDOM_POD -n payments-staging

# Monitor recovery time
start_time=$(date +%s)
kubectl wait --for=condition=Ready $RANDOM_POD -n payments-staging --timeout=60s
end_time=$(date +%s)
recovery_time=$((end_time - start_time))

echo "⏱️  Pod recovered in ${recovery_time}s"
```

## Operational Automation

### Health Check Script
```bash
#!/bin/bash
# /scripts/health-check.sh

check_component() {
    local component=$1
    local endpoint=$2
    
    response=$(curl -s -o /dev/null -w "%{http_code}" $endpoint)
    if [ "$response" = "200" ]; then
        echo "✅ $component: healthy"
        return 0
    else
        echo "❌ $component: unhealthy (HTTP $response)"
        return 1
    fi
}

# Check all components
check_component "Decision Engine" "http://decision-engine:8080/health" || FAILED=1
check_component "ISO8583 Adapter" "http://iso8583-adapter:8583/health" || FAILED=1  
check_component "HTTP Adapter" "http://http-adapter:8080/health" || FAILED=1
check_component "Redpanda" "http://redpanda:9644/v1/status/ready" || FAILED=1

if [ -n "$FAILED" ]; then
    echo "💥 Health check failed"
    exit 1
else
    echo "🎉 All components healthy"
fi
```

### Audit Verification
```go
// /scripts/audit-verify/main.go
func main() {
    environment := os.Args[1]
    
    // Connect to audit system
    auditor := audit.NewVerifier(environment)
    
    // Verify last 24 hours of events
    endTime := time.Now()
    startTime := endTime.Add(-24 * time.Hour)
    
    result, err := auditor.VerifyHashChain(startTime, endTime)
    if err != nil {
        log.Fatal("Verification failed:", err)
    }
    
    fmt.Printf("✅ Verified %d events, chain intact\n", result.EventCount)
    fmt.Printf("📊 Hash chain: %s -> %s\n", result.FirstHash[:8], result.LastHash[:8])
}
```