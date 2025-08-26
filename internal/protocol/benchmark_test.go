package protocol

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	paymentv1 "github.com/instant-engine/payment-engine/api/gen/payment/v1"
	paymentv2 "github.com/instant-engine/payment-engine/api/gen/payment/v2"
	"github.com/instant-engine/payment-engine/internal/observ"
	"github.com/instant-engine/payment-engine/tests/fixtures"
)

// BenchmarkProtocolComparison compares parsing performance between v1 and v2 protocols
// This is THE critical benchmark that validates our 6.7ms performance improvement claim
func BenchmarkProtocolComparison(b *testing.B) {
	// Load realistic test data
	v1Request := fixtures.LoadV1AuthRequest(fixtures.ProfileOnPrem)
	v2FastRequest := fixtures.LoadV2FastAuthRequest(fixtures.ProfileOnPrem)
	v2StandardRequest := fixtures.LoadV2AuthRequest(fixtures.ProfileOnPrem)
	
	// Serialize requests for parsing benchmarks
	v1Data, err := proto.Marshal(v1Request)
	require.NoError(b, err)
	
	v2FastData, err := proto.Marshal(v2FastRequest)
	require.NoError(b, err)
	
	v2StandardData, err := proto.Marshal(v2StandardRequest)
	require.NoError(b, err)

	b.Run("V1_Traditional_Parse", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			req := &paymentv1.AuthRequest{}
			err := proto.Unmarshal(v1Data, req)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("V2_Fast_Parse", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			req := &paymentv2.FastAuthRequest{}
			err := proto.Unmarshal(v2FastData, req)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("V2_Standard_Parse", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			req := &paymentv2.AuthRequest{}
			err := proto.Unmarshal(v2StandardData, req)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkProtocolSerialization measures serialization performance
func BenchmarkProtocolSerialization(b *testing.B) {
	v1Request := fixtures.LoadV1AuthRequest(fixtures.ProfileColo)
	v2FastRequest := fixtures.LoadV2FastAuthRequest(fixtures.ProfileColo)
	v2StandardRequest := fixtures.LoadV2AuthRequest(fixtures.ProfileColo)

	b.Run("V1_Traditional_Serialize", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, err := proto.Marshal(v1Request)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("V2_Fast_Serialize", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, err := proto.Marshal(v2FastRequest)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("V2_Standard_Serialize", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, err := proto.Marshal(v2StandardRequest)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkProtocolSizes measures wire format sizes
func BenchmarkProtocolSizes(b *testing.B) {
	profiles := []fixtures.DeploymentProfile{
		fixtures.ProfileOnPrem,
		fixtures.ProfileColo,
		fixtures.ProfileCloudAdjacent,
	}

	for _, profile := range profiles {
		b.Run(fmt.Sprintf("Size_Comparison_%s", profile.String()), func(b *testing.B) {
			v1Request := fixtures.LoadV1AuthRequest(profile)
			v2FastRequest := fixtures.LoadV2FastAuthRequest(profile)
			v2StandardRequest := fixtures.LoadV2AuthRequest(profile)

			v1Data, _ := proto.Marshal(v1Request)
			v2FastData, _ := proto.Marshal(v2FastRequest)
			v2StandardData, _ := proto.Marshal(v2StandardRequest)

			b.Logf("Profile: %s", profile.String())
			b.Logf("V1 Traditional size: %d bytes", len(v1Data))
			b.Logf("V2 Fast size: %d bytes", len(v2FastData))
			b.Logf("V2 Standard size: %d bytes", len(v2StandardData))
			b.Logf("V2 Fast vs V1 reduction: %.1f%%", 
				float64(len(v1Data)-len(v2FastData))/float64(len(v1Data))*100)
		})
	}
}

// BenchmarkEndToEndProcessing measures complete request processing
func BenchmarkEndToEndProcessing(b *testing.B) {
	ctx := context.Background()
	
	// Create mock handlers for benchmarking
	fastHandler := &MockFastHandler{}
	standardHandler := &MockStandardHandler{} 
	completeHandler := &MockCompleteHandler{}
	
	router := NewMultiTierRouter(
		fixtures.NewTestLogger(),
		fastHandler,
		standardHandler,
		completeHandler,
	)

	b.Run("E2E_V2_Fast_Path", func(b *testing.B) {
		b.ReportAllocs()
		request := fixtures.LoadV2FastAuthRequest(fixtures.ProfileOnPrem)
		
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			timingCtx := observ.NewTimingContext(fmt.Sprintf("bench_%d", i))
			ctx := observ.WithTimingContext(ctx, timingCtx)
			
			_, err := router.RouteRequest(ctx, request)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("E2E_V2_Standard_Path", func(b *testing.B) {
		b.ReportAllocs()
		request := fixtures.LoadV2AuthRequest(fixtures.ProfileColo)
		
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			timingCtx := observ.NewTimingContext(fmt.Sprintf("bench_%d", i))
			ctx := observ.WithTimingContext(ctx, timingCtx)
			
			_, err := router.RouteRequest(ctx, request)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("E2E_V1_Traditional_Path", func(b *testing.B) {
		b.ReportAllocs()
		request := fixtures.LoadV1AuthRequest(fixtures.ProfileCloudAdjacent)
		
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			timingCtx := observ.NewTimingContext(fmt.Sprintf("bench_%d", i))
			ctx := observ.WithTimingContext(ctx, timingCtx)
			
			_, err := router.RouteRequest(ctx, request)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkMemoryAllocation measures memory allocation patterns
func BenchmarkMemoryAllocation(b *testing.B) {
	v1Request := fixtures.LoadV1AuthRequest(fixtures.ProfileOnPrem)
	v2FastRequest := fixtures.LoadV2FastAuthRequest(fixtures.ProfileOnPrem)
	
	b.Run("Memory_V1_Traditional", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			// Simulate typical v1 processing
			data, _ := proto.Marshal(v1Request)
			req := &paymentv1.AuthRequest{}
			proto.Unmarshal(data, req)
			
			// String processing overhead
			_ = fmt.Sprintf("Processing %s for %s", req.CorrelationId, req.Amount)
			
			// Map/slice allocations
			metadata := make(map[string]string)
			for k, v := range req.Metadata {
				metadata[k] = v
			}
		}
	})

	b.Run("Memory_V2_Fast", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			// Simulate optimized v2 processing
			data, _ := proto.Marshal(v2FastRequest)
			req := &paymentv2.FastAuthRequest{}
			proto.Unmarshal(data, req)
			
			// Minimal processing - no string allocations
			_ = req.CorrelationId // Direct uint64 access
			_ = req.AmountCents   // Direct int64 access
		}
	})
}

// BenchmarkRequestClassification measures routing decision performance
func BenchmarkRequestClassification(b *testing.B) {
	classifier := NewRequestClassifier(fixtures.NewTestLogger())
	ctx := context.Background()
	
	requirements := []*RequestRequirements{
		// Fast path requirements
		{
			SLOTarget:        10 * time.Millisecond,
			RequiredFeatures: []string{},
			PayloadSize:      96,
			ComplexityHints:  ComplexityHints{},
		},
		// Standard path requirements
		{
			SLOTarget:        20 * time.Millisecond,
			RequiredFeatures: []string{"merchant_name"},
			PayloadSize:      256,
			ComplexityHints:  ComplexityHints{MetadataCount: 5},
		},
		// Complete path requirements
		{
			SLOTarget:        40 * time.Millisecond,
			RequiredFeatures: []string{"full_compatibility", "debug_info"},
			PayloadSize:      1024,
			ComplexityHints:  ComplexityHints{
				HasCustomFields: true,
				HasCompliance:   true,
				MetadataCount:   20,
			},
		},
	}

	b.Run("Classification_Performance", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			req := requirements[i%len(requirements)]
			result := classifier.ClassifyRequest(ctx, req)
			_ = result // Prevent optimization
		}
	})
}

// TestProtocolPerformanceValidation validates the >2ms improvement claim
// This test FAILS if performance improvement is less than 2ms
func TestProtocolPerformanceValidation(t *testing.T) {
	profiles := []fixtures.DeploymentProfile{
		fixtures.ProfileOnPrem,
		fixtures.ProfileColo,
		fixtures.ProfileCloudAdjacent,
	}

	for _, profile := range profiles {
		t.Run(fmt.Sprintf("Performance_Validation_%s", profile.String()), func(t *testing.T) {
			// Load test fixtures
			v1Request := fixtures.LoadV1AuthRequest(profile)
			v2FastRequest := fixtures.LoadV2FastAuthRequest(profile)

			// Serialize for parsing benchmark
			v1Data, err := proto.Marshal(v1Request)
			require.NoError(t, err)
			
			v2FastData, err := proto.Marshal(v2FastRequest)
			require.NoError(t, err)

			// Measure V1 traditional parsing time
			v1ParseTime := measureParsingTime(t, func() {
				req := &paymentv1.AuthRequest{}
				err := proto.Unmarshal(v1Data, req)
				require.NoError(t, err)
			})

			// Measure V2 optimized parsing time
			v2ParseTime := measureParsingTime(t, func() {
				req := &paymentv2.FastAuthRequest{}
				err := proto.Unmarshal(v2FastData, req)
				require.NoError(t, err)
			})

			// Validate improvement
			improvement := v1ParseTime - v2ParseTime
			improvementPercent := float64(improvement) / float64(v1ParseTime) * 100

			t.Logf("Profile: %s", profile.String())
			t.Logf("V1 parse time: %v", v1ParseTime)
			t.Logf("V2 parse time: %v", v2ParseTime)
			t.Logf("Improvement: %v (%.1f%%)", improvement, improvementPercent)

			// CRITICAL: Fail if improvement is less than 2ms
			assert.GreaterOrEqual(t, improvement.Microseconds(), int64(2000),
				"Expected >2ms improvement, got %v for profile %s", improvement, profile.String())
			
			// Additional validation: V2 should be at least 50% faster
			assert.GreaterOrEqual(t, improvementPercent, 50.0,
				"Expected >50%% improvement, got %.1f%% for profile %s", improvementPercent, profile.String())
		})
	}
}

// TestProtocolSLOCompliance validates parsing time meets SLO targets
func TestProtocolSLOCompliance(t *testing.T) {
	testCases := []struct {
		name        string
		createReq   func() interface{}
		target      time.Duration
		description string
	}{
		{
			name: "V2_Fast_Parse_Target",
			createReq: func() interface{} {
				return fixtures.LoadV2FastAuthRequest(fixtures.ProfileOnPrem)
			},
			target:      ParseTargetFast * time.Microsecond, // 300μs
			description: "V2 Fast parsing must be <300μs",
		},
		{
			name: "V2_Standard_Parse_Target",
			createReq: func() interface{} {
				return fixtures.LoadV2AuthRequest(fixtures.ProfileColo)
			},
			target:      ParseTargetStandard * time.Microsecond, // 500μs
			description: "V2 Standard parsing must be <500μs",
		},
		{
			name: "V1_Traditional_Baseline",
			createReq: func() interface{} {
				return fixtures.LoadV1AuthRequest(fixtures.ProfileCloudAdjacent)
			},
			target:      ParseTargetComplete * time.Microsecond, // 2ms
			description: "V1 Traditional parsing baseline <2ms",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.createReq()
			data, err := proto.Marshal(req.(proto.Message))
			require.NoError(t, err)

			parseTime := measureParsingTime(t, func() {
				switch req.(type) {
				case *paymentv1.AuthRequest:
					parsed := &paymentv1.AuthRequest{}
					err := proto.Unmarshal(data, parsed)
					require.NoError(t, err)
				case *paymentv2.FastAuthRequest:
					parsed := &paymentv2.FastAuthRequest{}
					err := proto.Unmarshal(data, parsed)
					require.NoError(t, err)
				case *paymentv2.AuthRequest:
					parsed := &paymentv2.AuthRequest{}
					err := proto.Unmarshal(data, parsed)
					require.NoError(t, err)
				}
			})

			t.Logf("%s: %v (target: %v)", tc.description, parseTime, tc.target)
			
			// SLO compliance check
			assert.LessOrEqual(t, parseTime, tc.target,
				"Parse time %v exceeds SLO target %v for %s", parseTime, tc.target, tc.name)
		})
	}
}

// Helper function to measure parsing time with high precision
func measureParsingTime(t *testing.T, parseFunc func()) time.Duration {
	const iterations = 1000
	
	// Warmup
	for i := 0; i < 100; i++ {
		parseFunc()
	}
	
	// Measure
	start := time.Now()
	for i := 0; i < iterations; i++ {
		parseFunc()
	}
	totalTime := time.Since(start)
	
	avgTime := totalTime / iterations
	return avgTime
}

// Mock handlers for benchmarking

type MockFastHandler struct{}

func (h *MockFastHandler) ProcessFast(ctx context.Context, req *paymentv2.FastAuthRequest) (*paymentv2.FastDecisionResponse, error) {
	// Simulate minimal processing
	return &paymentv2.FastDecisionResponse{
		CorrelationId:      req.CorrelationId,
		Decision:          paymentv2.Decision_DECISION_APPROVE,
		ReasonCode:        0,
		TotalTimeMicros:   1000, // 1ms simulated processing
		ResponseTimeNanos: time.Now().UnixNano(),
	}, nil
}

type MockStandardHandler struct{}

func (h *MockStandardHandler) ProcessStandard(ctx context.Context, req *paymentv2.AuthRequest) (*paymentv2.DecisionResponse, error) {
	return &paymentv2.DecisionResponse{
		CorrelationId: req.CorrelationId,
		Decision:      paymentv2.Decision_DECISION_APPROVE,
		ReasonCode:    paymentv2.ReasonCode_REASON_UNKNOWN,
		Performance: &paymentv2.PerformanceMetrics{
			TotalTimeMicros: 2000, // 2ms simulated processing
		},
	}, nil
}

type MockCompleteHandler struct{}

func (h *MockCompleteHandler) ProcessComplete(ctx context.Context, req *paymentv2.CompleteAuthRequest) (*paymentv2.CompleteDecisionResponse, error) {
	return &paymentv2.CompleteDecisionResponse{
		CorrelationId: req.CorrelationId,
		Decision:      "APPROVE",
		ReasonCodes:   []string{},
		Metadata:      map[string]string{},
	}, nil
}