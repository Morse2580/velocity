package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	paymentv1 "github.com/instant-engine/payment-engine/api/gen/payment/v1"
	paymentv2 "github.com/instant-engine/payment-engine/api/gen/payment/v2"
	"google.golang.org/protobuf/encoding/protojson"
)

// RealEngineClient communicates with the actual payment engine service
type RealEngineClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewRealEngineClient creates a client for the real payment engine
func NewRealEngineClient(baseURL string) *RealEngineClient {
	return &RealEngineClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     30 * time.Second,
			},
		},
	}
}

// Process sends requests to the real payment engine and returns responses
func (rec *RealEngineClient) Process(ctx context.Context, req interface{}) (interface{}, error) {
	switch r := req.(type) {
	case *paymentv1.AuthRequest:
		return rec.processV1AuthRequest(ctx, r)
	case *paymentv2.FastAuthRequest:
		return rec.processV2FastAuthRequest(ctx, r)
	case *paymentv2.AuthRequest:
		return rec.processV2AuthRequest(ctx, r)
	case *paymentv2.CompleteAuthRequest:
		return rec.processV2CompleteAuthRequest(ctx, r)
	default:
		return nil, fmt.Errorf("unsupported request type: %T", req)
	}
}

// Health checks the health of the real payment engine
func (rec *RealEngineClient) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", rec.baseURL+"/health", nil)
	if err != nil {
		return fmt.Errorf("failed to create health request: %w", err)
	}

	resp, err := rec.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("health check returned %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

// processV1AuthRequest handles V1 protocol requests
func (rec *RealEngineClient) processV1AuthRequest(ctx context.Context, req *paymentv1.AuthRequest) (*paymentv1.DecisionResponse, error) {
	// Convert to JSON for HTTP transport
	jsonData, err := protojson.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal V1 request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", rec.baseURL+"/api/v1/auth", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create V1 HTTP request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Protocol-Version", "v1")

	resp, err := rec.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("V1 request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("V1 request returned %d: %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read V1 response: %w", err)
	}

	var decision paymentv1.DecisionResponse
	if err := protojson.Unmarshal(respBody, &decision); err != nil {
		return nil, fmt.Errorf("failed to unmarshal V1 response: %w", err)
	}

	return &decision, nil
}

// processV2FastAuthRequest handles V2 Fast protocol requests
func (rec *RealEngineClient) processV2FastAuthRequest(ctx context.Context, req *paymentv2.FastAuthRequest) (*paymentv2.FastDecisionResponse, error) {
	// Convert to JSON for HTTP transport
	jsonData, err := protojson.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal V2 Fast request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", rec.baseURL+"/api/v2/auth/fast", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create V2 Fast HTTP request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Protocol-Version", "v2")
	httpReq.Header.Set("X-Message-Type", "FastAuthRequest")

	resp, err := rec.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("V2 Fast request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("V2 Fast request returned %d: %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read V2 Fast response: %w", err)
	}

	var decision paymentv2.FastDecisionResponse
	if err := protojson.Unmarshal(respBody, &decision); err != nil {
		return nil, fmt.Errorf("failed to unmarshal V2 Fast response: %w", err)
	}

	return &decision, nil
}

// processV2AuthRequest handles V2 Standard protocol requests
func (rec *RealEngineClient) processV2AuthRequest(ctx context.Context, req *paymentv2.AuthRequest) (*paymentv2.DecisionResponse, error) {
	jsonData, err := protojson.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal V2 request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", rec.baseURL+"/api/v2/auth", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create V2 HTTP request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Protocol-Version", "v2")
	httpReq.Header.Set("X-Message-Type", "AuthRequest")

	resp, err := rec.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("V2 request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("V2 request returned %d: %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read V2 response: %w", err)
	}

	var decision paymentv2.DecisionResponse
	if err := protojson.Unmarshal(respBody, &decision); err != nil {
		return nil, fmt.Errorf("failed to unmarshal V2 response: %w", err)
	}

	return &decision, nil
}

// processV2CompleteAuthRequest handles V2 Complete protocol requests
func (rec *RealEngineClient) processV2CompleteAuthRequest(ctx context.Context, req *paymentv2.CompleteAuthRequest) (*paymentv2.CompleteDecisionResponse, error) {
	jsonData, err := protojson.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal V2 Complete request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", rec.baseURL+"/api/v2/auth/complete", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create V2 Complete HTTP request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Protocol-Version", "v2")
	httpReq.Header.Set("X-Message-Type", "CompleteAuthRequest")

	resp, err := rec.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("V2 Complete request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("V2 Complete request returned %d: %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read V2 Complete response: %w", err)
	}

	var decision paymentv2.CompleteDecisionResponse
	if err := protojson.Unmarshal(respBody, &decision); err != nil {
		return nil, fmt.Errorf("failed to unmarshal V2 Complete response: %w", err)
	}

	return &decision, nil
}

// waitForInfrastructure waits for all required infrastructure services to be ready
func waitForInfrastructure(t interface{ Logf(format string, args ...interface{}) }) bool {
	services := []struct {
		name string
		url  string
	}{
		{"Payment Engine", "http://localhost:8080/health"},
		{"PostgreSQL", "http://localhost:8080/api/v1/health/postgres"},
		{"Redis", "http://localhost:8080/api/v1/health/redis"},
		{"Kafka/Redpanda", "http://localhost:8080/api/v1/health/kafka"},
		{"Vault", "http://localhost:8080/api/v1/health/vault"},
	}

	client := &http.Client{Timeout: 5 * time.Second}
	
	maxWait := 120 * time.Second
	deadline := time.Now().Add(maxWait)
	
	for time.Now().Before(deadline) {
		allReady := true
		
		for _, svc := range services {
			resp, err := client.Get(svc.url)
			if err != nil {
				t.Logf("Service %s not ready: %v", svc.name, err)
				allReady = false
				break
			}
			resp.Body.Close()
			
			if resp.StatusCode != http.StatusOK {
				t.Logf("Service %s returned %d", svc.name, resp.StatusCode)
				allReady = false
				break
			}
		}
		
		if allReady {
			t.Logf("All infrastructure services are ready")
			return true
		}
		
		time.Sleep(5 * time.Second)
	}
	
	t.Logf("Infrastructure services not ready after %v", maxWait)
	return false
}

// InfrastructureMetrics captures real infrastructure performance metrics
type InfrastructureMetrics struct {
	PostgresConnections int     `json:"postgres_connections"`
	PostgresLatencyP99  float64 `json:"postgres_latency_p99_ms"`
	RedisMemoryUsage    int64   `json:"redis_memory_usage_bytes"`
	RedisLatencyP99     float64 `json:"redis_latency_p99_ms"`
	KafkaProducerLag    int64   `json:"kafka_producer_lag"`
	KafkaConsumerLag    int64   `json:"kafka_consumer_lag"`
	PebbleCompactions   int64   `json:"pebble_compactions"`
	PebbleReadLatencyP99 float64 `json:"pebble_read_latency_p99_us"`
	VaultConnections    int     `json:"vault_connections"`
}

// GetInfrastructureMetrics retrieves real-time infrastructure metrics
func (rec *RealEngineClient) GetInfrastructureMetrics(ctx context.Context) (*InfrastructureMetrics, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", rec.baseURL+"/api/v1/metrics/infrastructure", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create metrics request: %w", err)
	}

	resp, err := rec.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("metrics request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("metrics request returned %d: %s", resp.StatusCode, string(body))
	}

	var metrics InfrastructureMetrics
	if err := json.NewDecoder(resp.Body).Decode(&metrics); err != nil {
		return nil, fmt.Errorf("failed to decode metrics: %w", err)
	}

	return &metrics, nil
}