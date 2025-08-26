#!/bin/bash
# Wait for all test infrastructure services to be ready

set -euo pipefail

# Service health check endpoints
SERVICES=(
    "payment-engine:http://localhost:8080/health"
    "postgres:http://localhost:8080/api/v1/health/postgres"
    "redis:http://localhost:8080/api/v1/health/redis"
    "kafka:http://localhost:8080/api/v1/health/kafka"
    "vault:http://localhost:8080/api/v1/health/vault"
)

MAX_WAIT_TIME=120
SLEEP_INTERVAL=5

echo "Waiting for services to be ready..."

start_time=$(date +%s)
all_ready=false

while [[ "$all_ready" == "false" ]]; do
    current_time=$(date +%s)
    elapsed=$((current_time - start_time))
    
    if [[ $elapsed -ge $MAX_WAIT_TIME ]]; then
        echo "❌ Timeout waiting for services after ${MAX_WAIT_TIME}s"
        exit 1
    fi
    
    all_ready=true
    
    for service_config in "${SERVICES[@]}"; do
        IFS=':' read -r service_name endpoint <<< "$service_config"
        
        if ! curl -sf "$endpoint" >/dev/null 2>&1; then
            echo "⏳ Waiting for $service_name... (${elapsed}s elapsed)"
            all_ready=false
            break
        fi
    done
    
    if [[ "$all_ready" == "false" ]]; then
        sleep $SLEEP_INTERVAL
    fi
done

echo "✅ All services are ready after ${elapsed}s"