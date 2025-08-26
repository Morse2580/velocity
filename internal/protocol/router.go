package protocol

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	paymentv1 "github.com/instant-engine/payment-engine/api/gen/payment/v1"
	paymentv2 "github.com/instant-engine/payment-engine/api/gen/payment/v2"
	"github.com/instant-engine/payment-engine/internal/observ"
)

// EndpointType represents the different performance tiers
type EndpointType int

const (
	EndpointFast EndpointType = iota     // Ultra-fast 96-byte optimized
	EndpointStandard                     // Balanced performance/features
	EndpointComplete                     // Full feature set
)

func (e EndpointType) String() string {
	switch e {
	case EndpointFast:
		return "fast"
	case EndpointStandard:
		return "standard"
	case EndpointComplete:
		return "complete"
	default:
		return "unknown"
	}
}

// SLO targets per endpoint (microseconds)
const (
	SLOFastP99     = 12000  // 12ms for ultra-fast path
	SLOStandardP99 = 20000  // 20ms for standard path  
	SLOCompleteP99 = 40000  // 40ms for complete path
	
	// Parsing time targets
	ParseTargetFast     = 300   // 300μs for fast parsing
	ParseTargetStandard = 500   // 500μs for standard parsing
	ParseTargetComplete = 2000  // 2ms for complete parsing (traditional)
)

// RequestClassifier determines optimal routing based on SLO and feature requirements
type RequestClassifier struct {
	logger *zap.Logger
}

// NewRequestClassifier creates a request classifier
func NewRequestClassifier(logger *zap.Logger) *RequestClassifier {
	return &RequestClassifier{
		logger: logger,
	}
}

// ClassificationResult contains routing decision and metadata
type ClassificationResult struct {
	Endpoint        EndpointType
	SLOTarget       time.Duration
	ParseTarget     time.Duration
	FeatureLevel    string
	ReasonCode      string
	UsesVelocityHints bool
}

// ClassifyRequest determines which endpoint to use based on requirements
func (rc *RequestClassifier) ClassifyRequest(ctx context.Context, requirements *RequestRequirements) *ClassificationResult {
	tc, hasTimingContext := observ.FromContext(ctx)
	if hasTimingContext {
		tc.StartStage("request_classification")
		defer tc.EndStage("request_classification", nil)
	}

	result := &ClassificationResult{}

	// Decision tree for endpoint selection
	switch {
	case rc.shouldUseFastPath(requirements):
		result.Endpoint = EndpointFast
		result.SLOTarget = SLOFastP99 * time.Microsecond
		result.ParseTarget = ParseTargetFast * time.Microsecond
		result.FeatureLevel = "minimal"
		result.ReasonCode = "ultra_low_latency_required"
		result.UsesVelocityHints = true

	case rc.shouldUseStandardPath(requirements):
		result.Endpoint = EndpointStandard
		result.SLOTarget = SLOStandardP99 * time.Microsecond
		result.ParseTarget = ParseTargetStandard * time.Microsecond
		result.FeatureLevel = "balanced"
		result.ReasonCode = "balanced_performance_features"
		result.UsesVelocityHints = true

	default:
		result.Endpoint = EndpointComplete
		result.SLOTarget = SLOCompleteP99 * time.Microsecond
		result.ParseTarget = ParseTargetComplete * time.Microsecond
		result.FeatureLevel = "complete"
		result.ReasonCode = "full_features_required"
		result.UsesVelocityHints = false
	}

	rc.logger.Debug("Request classified",
		zap.String("endpoint", result.Endpoint.String()),
		zap.Duration("slo_target", result.SLOTarget),
		zap.Duration("parse_target", result.ParseTarget),
		zap.String("reason", result.ReasonCode),
	)

	return result
}

// RequestRequirements specifies what the client needs
type RequestRequirements struct {
	SLOTarget        time.Duration // Required response time
	RequiredFeatures []string      // List of required features
	ClientType       string        // Client identifier
	PayloadSize      int           // Estimated request size
	ComplexityHints  ComplexityHints
}

// ComplexityHints help classify request complexity
type ComplexityHints struct {
	HasCustomFields    bool
	HasComplexRules    bool
	RequiresDetailedML bool
	NeedsDebugInfo     bool
	HasCompliance      bool
	MetadataCount      int
}

// Fast path decision logic
func (rc *RequestClassifier) shouldUseFastPath(req *RequestRequirements) bool {
	// Ultra-strict criteria for fast path
	return req.SLOTarget <= 15*time.Millisecond &&
		len(req.RequiredFeatures) == 0 &&
		req.PayloadSize <= 200 && // Small payload
		!req.ComplexityHints.HasCustomFields &&
		!req.ComplexityHints.RequiresDetailedML &&
		!req.ComplexityHints.NeedsDebugInfo &&
		req.ComplexityHints.MetadataCount == 0
}

// Standard path decision logic  
func (rc *RequestClassifier) shouldUseStandardPath(req *RequestRequirements) bool {
	// Moderate criteria for standard path
	return req.SLOTarget <= 25*time.Millisecond &&
		len(req.RequiredFeatures) <= 5 &&
		req.PayloadSize <= 1024 && // Medium payload
		!req.ComplexityHints.HasCompliance &&
		req.ComplexityHints.MetadataCount <= 10
}

// Multi-tier router that directs requests to appropriate endpoints
type MultiTierRouter struct {
	classifier   *RequestClassifier
	fastHandler  FastRequestHandler
	stdHandler   StandardRequestHandler
	complHandler CompleteRequestHandler
	logger       *zap.Logger
}

// Handler interfaces for different endpoints
type FastRequestHandler interface {
	ProcessFast(ctx context.Context, req *paymentv2.FastAuthRequest) (*paymentv2.FastDecisionResponse, error)
}

type StandardRequestHandler interface {
	ProcessStandard(ctx context.Context, req *paymentv2.AuthRequest) (*paymentv2.DecisionResponse, error)
}

type CompleteRequestHandler interface {
	ProcessComplete(ctx context.Context, req *paymentv2.CompleteAuthRequest) (*paymentv2.CompleteDecisionResponse, error)
}

// NewMultiTierRouter creates a router with all endpoints
func NewMultiTierRouter(
	logger *zap.Logger,
	fastHandler FastRequestHandler,
	stdHandler StandardRequestHandler,
	complHandler CompleteRequestHandler,
) *MultiTierRouter {
	return &MultiTierRouter{
		classifier:   NewRequestClassifier(logger),
		fastHandler:  fastHandler,
		stdHandler:   stdHandler,
		complHandler: complHandler,
		logger:       logger,
	}
}

// RouteRequest processes a request using the appropriate endpoint
func (mtr *MultiTierRouter) RouteRequest(ctx context.Context, req interface{}) (interface{}, error) {
	tc, hasTimingContext := observ.FromContext(ctx)
	if hasTimingContext {
		tc.StartStage("route_request")
		defer tc.EndStage("route_request", nil)
	}

	// Analyze the request to determine requirements
	requirements := mtr.analyzeRequest(req)
	
	// Classify the request
	classification := mtr.classifier.ClassifyRequest(ctx, requirements)
	
	// Log routing decision
	mtr.logger.Info("Routing request",
		zap.String("endpoint", classification.Endpoint.String()),
		zap.Duration("slo_target", classification.SLOTarget),
		zap.String("reason", classification.ReasonCode),
	)

	// Route to appropriate handler
	switch classification.Endpoint {
	case EndpointFast:
		return mtr.routeToFast(ctx, req, classification)
	case EndpointStandard:
		return mtr.routeToStandard(ctx, req, classification)
	case EndpointComplete:
		return mtr.routeToComplete(ctx, req, classification)
	default:
		return nil, fmt.Errorf("unknown endpoint type: %v", classification.Endpoint)
	}
}

// Analysis functions

func (mtr *MultiTierRouter) analyzeRequest(req interface{}) *RequestRequirements {
	requirements := &RequestRequirements{
		SLOTarget:        20 * time.Millisecond, // Default target
		RequiredFeatures: []string{},
		PayloadSize:      estimatePayloadSize(req),
		ComplexityHints:  analyzeComplexity(req),
	}

	// Type-specific analysis
	switch r := req.(type) {
	case *paymentv2.FastAuthRequest:
		requirements.SLOTarget = 12 * time.Millisecond
		requirements.ClientType = "fast_client"
		
	case *paymentv2.AuthRequest:
		requirements.SLOTarget = 20 * time.Millisecond
		requirements.ClientType = "standard_client"
		if r.MerchantName != "" {
			requirements.RequiredFeatures = append(requirements.RequiredFeatures, "merchant_name")
		}
		
	case *paymentv2.CompleteAuthRequest:
		requirements.SLOTarget = 40 * time.Millisecond
		requirements.ClientType = "complete_client"
		requirements.RequiredFeatures = append(requirements.RequiredFeatures, "full_compatibility")
		
	case *paymentv1.AuthRequest:
		// Legacy v1 request - route to complete endpoint
		requirements.SLOTarget = 50 * time.Millisecond
		requirements.ClientType = "legacy_client"
		requirements.RequiredFeatures = append(requirements.RequiredFeatures, "v1_compatibility")
	}

	return requirements
}

func estimatePayloadSize(req interface{}) int {
	// Rough payload size estimation
	switch req.(type) {
	case *paymentv2.FastAuthRequest:
		return 96 // Fixed size
	case *paymentv2.AuthRequest:
		return 256 // Estimated size
	case *paymentv2.CompleteAuthRequest:
		return 1024 // Larger payload
	case *paymentv1.AuthRequest:
		return 2048 // Traditional large payload
	default:
		return 512 // Default estimate
	}
}

func analyzeComplexity(req interface{}) ComplexityHints {
	hints := ComplexityHints{}

	switch r := req.(type) {
	case *paymentv2.CompleteAuthRequest:
		hints.HasCustomFields = len(r.CustomFields) > 0
		hints.RequiresDetailedML = r.RiskContext != nil
		hints.HasCompliance = r.ComplianceContext != nil
		hints.MetadataCount = len(r.Metadata)
		hints.NeedsDebugInfo = len(r.Tags) > 0
		
	case *paymentv1.AuthRequest:
		hints.HasCustomFields = len(r.CustomFields) > 0
		hints.MetadataCount = len(r.Metadata)
		hints.NeedsDebugInfo = len(r.Tags) > 0
		hints.HasComplexRules = true // Assume complex for v1
	}

	return hints
}

// Routing implementation functions

func (mtr *MultiTierRouter) routeToFast(ctx context.Context, req interface{}, classification *ClassificationResult) (interface{}, error) {
	tc, hasTimingContext := observ.FromContext(ctx)
	if hasTimingContext {
		tc.StartStage("route_to_fast")
		defer tc.EndStage("route_to_fast", nil)
	}

	// Convert request to FastAuthRequest if needed
	fastReq, err := mtr.convertToFastRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to convert to fast request: %w", err)
	}

	// Set SLO context
	ctx = mtr.setSLOContext(ctx, classification)

	// Process using fast handler
	return mtr.fastHandler.ProcessFast(ctx, fastReq)
}

func (mtr *MultiTierRouter) routeToStandard(ctx context.Context, req interface{}, classification *ClassificationResult) (interface{}, error) {
	tc, hasTimingContext := observ.FromContext(ctx)
	if hasTimingContext {
		tc.StartStage("route_to_standard")
		defer tc.EndStage("route_to_standard", nil)
	}

	// Convert request to AuthRequest if needed
	stdReq, err := mtr.convertToStandardRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to convert to standard request: %w", err)
	}

	// Set SLO context
	ctx = mtr.setSLOContext(ctx, classification)

	// Process using standard handler
	return mtr.stdHandler.ProcessStandard(ctx, stdReq)
}

func (mtr *MultiTierRouter) routeToComplete(ctx context.Context, req interface{}, classification *ClassificationResult) (interface{}, error) {
	tc, hasTimingContext := observ.FromContext(ctx)
	if hasTimingContext {
		tc.StartStage("route_to_complete")
		defer tc.EndStage("route_to_complete", nil)
	}

	// Convert request to CompleteAuthRequest if needed
	complReq, err := mtr.convertToCompleteRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to convert to complete request: %w", err)
	}

	// Set SLO context
	ctx = mtr.setSLOContext(ctx, classification)

	// Process using complete handler
	return mtr.complHandler.ProcessComplete(ctx, complReq)
}

// Request conversion functions

func (mtr *MultiTierRouter) convertToFastRequest(req interface{}) (*paymentv2.FastAuthRequest, error) {
	switch r := req.(type) {
	case *paymentv2.FastAuthRequest:
		return r, nil // Already fast request
		
	case *paymentv2.AuthRequest:
		// Convert from standard to fast (lose some data)
		return &paymentv2.FastAuthRequest{
			CorrelationId:     r.CorrelationId,
			PanTokenHash:      r.PanTokenHash,
			AmountCents:       r.AmountCents,
			CurrencyCode:      r.CurrencyCode,
			Mcc:               r.Mcc,
			MerchantIdHash:    r.MerchantIdHash,
			TerminalId:        r.TerminalId,
			CountryCode:       r.CountryCode,
			LatitudeE7:        r.LatitudeE7,
			LongitudeE7:       r.LongitudeE7,
			RequestTimeNanos:  r.RequestTimeNanos,
			ChannelType:       uint32(r.ChannelType),
			TransactionType:   uint32(r.TransactionType),
			DailyCountHint:    r.VelocityHints.DailyCount,
			DailyAmountHint:   r.VelocityHints.DailyAmountCents,
			VelocityFlags:     r.VelocityHints.PatternFlags,
		}, nil
		
	default:
		return nil, fmt.Errorf("cannot convert %T to FastAuthRequest", req)
	}
}

func (mtr *MultiTierRouter) convertToStandardRequest(req interface{}) (*paymentv2.AuthRequest, error) {
	switch r := req.(type) {
	case *paymentv2.AuthRequest:
		return r, nil // Already standard request
		
	case *paymentv2.FastAuthRequest:
		// Convert from fast to standard (add default values)
		return &paymentv2.AuthRequest{
			CorrelationId:    r.CorrelationId,
			PanTokenHash:     r.PanTokenHash,
			AmountCents:      r.AmountCents,
			CurrencyCode:     r.CurrencyCode,
			Mcc:              r.Mcc,
			MerchantIdHash:   r.MerchantIdHash,
			TerminalId:       r.TerminalId,
			CountryCode:      r.CountryCode,
			LatitudeE7:       r.LatitudeE7,
			LongitudeE7:      r.LongitudeE7,
			RequestTimeNanos: r.RequestTimeNanos,
			ChannelType:      paymentv2.ChannelType(r.ChannelType),
			TransactionType:  paymentv2.TransactionType(r.TransactionType),
			VelocityHints: &paymentv2.VelocityHints{
				DailyCount:       r.DailyCountHint,
				DailyAmountCents: r.DailyAmountHint,
				PatternFlags:     r.VelocityFlags,
			},
		}, nil
		
	default:
		return nil, fmt.Errorf("cannot convert %T to AuthRequest", req)
	}
}

func (mtr *MultiTierRouter) convertToCompleteRequest(req interface{}) (*paymentv2.CompleteAuthRequest, error) {
	switch r := req.(type) {
	case *paymentv2.CompleteAuthRequest:
		return r, nil // Already complete request
		
	case *paymentv1.AuthRequest:
		// Convert from v1 to complete v2
		return &paymentv2.CompleteAuthRequest{
			CorrelationId:   r.CorrelationId,
			PanToken:        r.PanToken,
			Amount:          r.Amount,
			CurrencyCode:    r.CurrencyCode,
			TransactionType: r.TransactionType,
			Channel:         r.Channel,
			TimestampNanos:  r.Timestamp.AsTime().UnixNano(),
			Tags:            r.Tags,
			Metadata:        r.Metadata,
			CustomFields:    convertCustomFields(r.CustomFields),
			Merchant:        convertMerchantInfo(r.Merchant),
			Location:        convertLocationInfo(r.Location),
		}, nil
		
	default:
		return nil, fmt.Errorf("cannot convert %T to CompleteAuthRequest", req)
	}
}

// Helper conversion functions

func convertCustomFields(v1Fields []*paymentv1.CustomField) []*paymentv2.CustomField {
	if v1Fields == nil {
		return nil
	}
	
	v2Fields := make([]*paymentv2.CustomField, len(v1Fields))
	for i, field := range v1Fields {
		v2Fields[i] = &paymentv2.CustomField{
			Name:  field.Name,
			Value: field.Value,
			Type:  field.Type,
		}
	}
	return v2Fields
}

func convertMerchantInfo(v1Merchant *paymentv1.MerchantInfo) *paymentv2.CompleteMerchantInfo {
	if v1Merchant == nil {
		return nil
	}
	
	return &paymentv2.CompleteMerchantInfo{
		MerchantId:           v1Merchant.MerchantId,
		TerminalId:           v1Merchant.TerminalId,
		MerchantName:         v1Merchant.MerchantName,
		MerchantCategoryCode: v1Merchant.MerchantCategoryCode,
		Industry:             v1Merchant.Industry,
		Phone:                v1Merchant.Phone,
		Email:                v1Merchant.Email,
	}
}

func convertLocationInfo(v1Location *paymentv1.LocationInfo) *paymentv2.CompleteLocationInfo {
	if v1Location == nil {
		return nil
	}
	
	return &paymentv2.CompleteLocationInfo{
		Latitude:     v1Location.Latitude,
		Longitude:    v1Location.Longitude,
		CountryCode:  v1Location.CountryCode,
		Region:       v1Location.Region,
		City:         v1Location.City,
		PostalCode:   v1Location.PostalCode,
		AddressLine1: v1Location.AddressLine1,
		AddressLine2: v1Location.AddressLine2,
	}
}

// SLO context management

type sloContextKey string

const SLOContextKey sloContextKey = "slo_context"

type SLOContext struct {
	Target       time.Duration
	ParseTarget  time.Duration
	Endpoint     EndpointType
	StartTime    time.Time
}

func (mtr *MultiTierRouter) setSLOContext(ctx context.Context, classification *ClassificationResult) context.Context {
	sloCtx := &SLOContext{
		Target:      classification.SLOTarget,
		ParseTarget: classification.ParseTarget,
		Endpoint:    classification.Endpoint,
		StartTime:   time.Now(),
	}
	return context.WithValue(ctx, SLOContextKey, sloCtx)
}

func GetSLOContext(ctx context.Context) (*SLOContext, bool) {
	sloCtx, ok := ctx.Value(SLOContextKey).(*SLOContext)
	return sloCtx, ok
}