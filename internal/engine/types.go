package engine

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

// DecisionType represents the possible authorization decisions
type DecisionType int

const (
	DecisionUnknown DecisionType = iota
	DecisionApprove
	DecisionDecline  
	DecisionReview
)

func (d DecisionType) String() string {
	switch d {
	case DecisionApprove:
		return "APPROVE"
	case DecisionDecline:
		return "DECLINE"
	case DecisionReview:
		return "REVIEW"
	default:
		return "UNKNOWN"
	}
}

// AuthRequest represents an incoming authorization request
type AuthRequest struct {
	// Core identification and correlation
	CorrelationID string `json:"correlation_id" validate:"required,uuid4"`
	
	// Payment details (PAN is tokenized by adapters)
	PANToken     string          `json:"pan_token" validate:"required,min=16"`
	Amount       decimal.Decimal `json:"amount" validate:"required,gt=0"`
	CurrencyCode string          `json:"currency_code" validate:"required,len=3"`
	
	// Merchant information
	MerchantID         string `json:"merchant_id" validate:"required"`
	MerchantCategoryCode string `json:"mcc" validate:"required,len=4"`
	
	// Geographic and contextual data
	Location *GeoLocation `json:"location,omitempty"`
	
	// Transaction context
	TransactionType string            `json:"transaction_type" validate:"required"`
	Channel         string            `json:"channel" validate:"required"`
	Metadata        map[string]string `json:"metadata,omitempty"`
	
	// Timing (set by adapter)
	ReceivedAt time.Time `json:"received_at"`
}

// DecisionResponse represents the authorization decision response
type DecisionResponse struct {
	// Request correlation
	CorrelationID string `json:"correlation_id"`
	
	// Decision outcome
	Decision   DecisionType `json:"decision"`
	ReasonCode string       `json:"reason_code,omitempty"` // Always present for DECLINE/REVIEW
	
	// Performance metrics
	ProcessingTimeUs int64                  `json:"processing_time_us"`
	StageMetrics     map[string]StageMetric `json:"stage_metrics,omitempty"`
	
	// Additional context
	RiskScore    *float64          `json:"risk_score,omitempty"`
	RuleMatches  []string          `json:"rule_matches,omitempty"`
	AuditTrailID string            `json:"audit_trail_id,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	
	// Response timing
	GeneratedAt time.Time `json:"generated_at"`
}

// StageMetric captures timing and status for a pipeline stage
type StageMetric struct {
	DurationUs int64  `json:"duration_us"`
	Status     string `json:"status"` // "success", "error", "skipped"
	Error      string `json:"error,omitempty"`
}

// GeoLocation represents geographic context
type GeoLocation struct {
	Latitude   float64 `json:"latitude" validate:"gte=-90,lte=90"`
	Longitude  float64 `json:"longitude" validate:"gte=-180,lte=180"`
	CountryCode string `json:"country_code" validate:"required,len=2"`
	PostalCode  string `json:"postal_code,omitempty"`
	City        string `json:"city,omitempty"`
}

// VelocityKey represents a key for velocity tracking
type VelocityKey struct {
	PANToken   string
	MerchantID string  
	TimeWindow string // "1m", "1h", "1d", etc.
}

// VelocityData tracks spending patterns for risk assessment
type VelocityData struct {
	Key           VelocityKey
	Count         int64
	TotalAmount   decimal.Decimal
	LastUpdated   time.Time
	WindowStart   time.Time
	WindowEnd     time.Time
}

// RuleContext provides data for rule evaluation
type RuleContext struct {
	Request    *AuthRequest
	Velocity   map[string]*VelocityData
	MLFeatures map[string]float64
	Historical map[string]interface{} // Historical patterns, fraud indicators, etc.
}

// ProcessingContext holds all data needed for decision processing
type ProcessingContext struct {
	// Original request
	Request *AuthRequest
	
	// Processing state
	Rules      *RuleContext
	MLFeatures map[string]float64
	MLScore    *float64
	
	// Intermediate results
	RuleResults   map[string]RuleResult
	VelocityData  map[string]*VelocityData
	
	// Decision tracking
	Decision    DecisionType
	ReasonCodes []string
	RiskScore   *float64
	
	// Context propagation
	Context context.Context
}

// RuleResult represents the outcome of a single rule evaluation
type RuleResult struct {
	RuleID      string
	Matched     bool
	Score       float64
	ReasonCode  string
	Details     map[string]interface{}
	DurationUs  int64
}

// Reason code taxonomy (as specified in claude.md)
const (
	// Rules-based reason codes (R001-R999)
	ReasonVelocityExceeded = "R001_VELOCITY_EXCEEDED"
	ReasonAmountLimit      = "R002_AMOUNT_LIMIT"
	ReasonGeoRestriction   = "R003_GEO_RESTRICTION"
	ReasonMerchantBlocked  = "R004_MERCHANT_BLOCKED"
	ReasonCardSuspended    = "R005_CARD_SUSPENDED"
	ReasonInvalidMCC       = "R006_INVALID_MCC"
	ReasonTimeRestriction  = "R007_TIME_RESTRICTION"
	
	// ML-based reason codes (M001-M999)  
	ReasonMLHighRisk    = "M201_ML_HIGH_RISK"
	ReasonMLReviewQueue = "M202_ML_REVIEW_QUEUE"
	ReasonMLAnomaly     = "M203_ML_ANOMALY"
	ReasonMLModelError  = "M204_ML_MODEL_ERROR"
	
	// System reason codes (S001-S999)
	ReasonSystemError     = "S001_SYSTEM_ERROR"  
	ReasonTimeout         = "S002_TIMEOUT"
	ReasonStateUnavailable = "S003_STATE_UNAVAILABLE"
	ReasonAuditFailure    = "S004_AUDIT_FAILURE"
	ReasonTokenInvalid    = "S005_TOKEN_INVALID"
)

// Engine interface defines the core decision processing
type Engine interface {
	// Process makes an authorization decision
	Process(ctx context.Context, req *AuthRequest) (*DecisionResponse, error)
	
	// Health checking
	Health(ctx context.Context) error
	
	// Graceful shutdown
	Close() error
}

// Adapter interface for protocol-specific message handling
type Adapter interface {
	// Parse incoming message to AuthRequest
	Parse(ctx context.Context, rawMessage []byte) (*AuthRequest, error)
	
	// Format DecisionResponse to protocol-specific response
	Format(ctx context.Context, response *DecisionResponse) ([]byte, error)
	
	// Protocol identification
	Protocol() string
	
	// Health checking
	Health(ctx context.Context) error
}

// StateStore interface for velocity and historical data
type StateStore interface {
	// Get retrieves a value by key
	Get(ctx context.Context, key []byte) ([]byte, error)
	
	// Set stores a value with optional TTL
	Set(ctx context.Context, key, value []byte, ttl time.Duration) error
	
	// Update atomically updates velocity counters
	UpdateVelocity(ctx context.Context, key VelocityKey, amount decimal.Decimal) (*VelocityData, error)
	
	// Batch operations for efficiency
	GetBatch(ctx context.Context, keys [][]byte) (map[string][]byte, error)
	SetBatch(ctx context.Context, kvPairs map[string][]byte, ttl time.Duration) error
	
	// Cleanup and maintenance
	Close() error
}

// RulesEngine interface for business rule evaluation  
type RulesEngine interface {
	// Evaluate runs all applicable rules against the context
	Evaluate(ctx context.Context, ruleCtx *RuleContext) (map[string]RuleResult, error)
	
	// LoadRules reloads rules from configuration
	LoadRules(ctx context.Context) error
	
	// Health checking
	Health(ctx context.Context) error
}

// MLEngine interface for machine learning inference
type MLEngine interface {
	// Predict runs ML inference and returns risk score
	Predict(ctx context.Context, features map[string]float64) (float64, error)
	
	// ExtractFeatures creates ML feature vector from request context
	ExtractFeatures(ctx context.Context, ruleCtx *RuleContext) (map[string]float64, error)
	
	// Model management
	LoadModel(ctx context.Context, modelPath string) error
	
	// Health checking  
	Health(ctx context.Context) error
}

// AuditLogger interface for tamper-evident audit trail
type AuditLogger interface {
	// LogDecision records a decision with hash chaining
	LogDecision(ctx context.Context, req *AuthRequest, resp *DecisionResponse) (string, error)
	
	// LogEvent records system events
	LogEvent(ctx context.Context, eventType string, data map[string]interface{}) error
	
	// Health checking
	Health(ctx context.Context) error
	
	// Flush ensures all events are persisted
	Flush(ctx context.Context) error
}