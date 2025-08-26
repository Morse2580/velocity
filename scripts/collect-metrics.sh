#!/bin/bash
# Collect infrastructure metrics during testing

set -euo pipefail

# Query Prometheus for infrastructure metrics
PROMETHEUS_URL="http://localhost:9000"

collect_metric() {
    local metric_name="$1"
    local query="$2"
    
    curl -s "${PROMETHEUS_URL}/api/v1/query" \
        --data-urlencode "query=${query}" \
        | jq -r ".data.result[0].value[1] // \"0\"" 2>/dev/null || echo "0"
}

# Collect key infrastructure metrics
postgres_connections=$(collect_metric "postgres_connections" "pg_stat_database_numbackends")
postgres_latency_p99=$(collect_metric "postgres_latency_p99" "histogram_quantile(0.99, rate(pg_stat_statements_total_time_bucket[5m]))")
redis_memory_usage=$(collect_metric "redis_memory_usage" "redis_memory_used_bytes")
redis_latency_p99=$(collect_metric "redis_latency_p99" "histogram_quantile(0.99, rate(redis_commands_duration_seconds_bucket[5m]))")
kafka_producer_lag=$(collect_metric "kafka_producer_lag" "kafka_producer_record_send_total - kafka_producer_record_send_success_total")
kafka_consumer_lag=$(collect_metric "kafka_consumer_lag" "kafka_consumer_lag_max")
pebble_compactions=$(collect_metric "pebble_compactions" "pebble_compaction_count_total")
pebble_read_latency_p99=$(collect_metric "pebble_read_latency_p99" "histogram_quantile(0.99, rate(pebble_read_latency_microseconds_bucket[5m]))")
vault_connections=$(collect_metric "vault_connections" "vault_core_active_entities")

# Output JSON
cat << EOF
{
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "postgres_connections": $postgres_connections,
  "postgres_latency_p99_ms": $postgres_latency_p99,
  "redis_memory_usage_bytes": $redis_memory_usage,
  "redis_latency_p99_ms": $redis_latency_p99,
  "kafka_producer_lag": $kafka_producer_lag,
  "kafka_consumer_lag": $kafka_consumer_lag,
  "pebble_compactions": $pebble_compactions,
  "pebble_read_latency_p99_us": $pebble_read_latency_p99,
  "vault_connections": $vault_connections
}
EOF