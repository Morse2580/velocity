package velocity

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"

	paymentv2 "github.com/instant-engine/payment-engine/api/gen/payment/v2"
	"github.com/instant-engine/payment-engine/internal/engine"
	"github.com/instant-engine/payment-engine/internal/observ"
)

// VelocityPreprocessor computes velocity hints in adapters BEFORE engine processing
// This avoids expensive state lookups in the critical path
type VelocityPreprocessor interface {
	// ComputeHints calculates velocity context for different hint levels
	ComputeHints(ctx context.Context, level VelocityHintsLevel, req *RawAuthRequest) (*VelocityHints, error)
	
	// PrewarmCache loads frequently accessed velocity data into hot cache
	PrewarmCache(ctx context.Context, keys []VelocityKey) error
	
	// Health checking
	Health(ctx context.Context) error
}

// VelocityHintsLevel determines the depth of velocity computation
type VelocityHintsLevel int

const (
	HintsNone     VelocityHintsLevel = 0 // Fast path - no hints computed
	HintsBasic    VelocityHintsLevel = 1 // Standard path - basic velocity data
	HintsComplete VelocityHintsLevel = 2 // Complete path - full velocity context
)

func (level VelocityHintsLevel) String() string {
	switch level {
	case HintsNone:
		return "none"
	case HintsBasic:
		return "basic"
	case HintsComplete:
		return "complete"
	default:
		return "unknown"
	}
}

// RawAuthRequest represents pre-processed request data from adapters
type RawAuthRequest struct {
	CorrelationID    string
	PANTokenHash     uint64    // Hashed PAN token for velocity tracking
	AmountCents      int64     // Amount in smallest currency unit
	CurrencyCode     string    // ISO currency code
	MerchantIDHash   uint64    // Hashed merchant identifier
	TerminalID       uint64    // Terminal identifier
	CountryCode      uint32    // ISO country code as uint32
	TransactionType  string    // Transaction type
	ChannelType      string    // Channel type
	RequestTime      time.Time // Request timestamp
	
	// Additional context for velocity computation
	CustomerRegion   string    // Customer's home region
	MerchantRegion   string    // Merchant's region
	PaymentMethod    string    // Payment method type
}

// VelocityHints contains pre-computed velocity data to avoid state lookups
type VelocityHints struct {
	// Basic hints (HintsBasic level)
	DailyCount       int32  // Transaction count today
	DailyAmountCents int64  // Amount spent today
	
	// Extended hints (HintsComplete level)  
	WeeklyCount        int32  // Transaction count this week
	WeeklyAmountCents  int64  // Amount spent this week
	MonthlyCount       int32  // Transaction count this month
	MonthlyAmountCents int64  // Amount spent this month
	
	// Pattern flags (bitfield for fast evaluation)
	PatternFlags VelocityPatternFlags
	
	// Last transaction context
	LastTransactionTime   time.Time
	LastTransactionAmount int64
	LastMerchantID        uint64
	
	// Risk indicators
	SuspiciousPatterns    uint32 // Bitfield of detected patterns
	CrossBorderCount      int32  // Cross-border transactions today
	HighRiskMerchantCount int32  // High-risk merchant interactions
}

// VelocityPatternFlags represents behavioral patterns as bitfield
type VelocityPatternFlags uint32

const (
	// Spending patterns (bits 0-7)
	PatternHighFrequency      VelocityPatternFlags = 1 << 0 // >10 txns/hour
	PatternLargeAmounts       VelocityPatternFlags = 1 << 1 // >$1000 transactions
	PatternRoundAmounts       VelocityPatternFlags = 1 << 2 // Round number amounts
	PatternRepeatAmounts      VelocityPatternFlags = 1 << 3 // Repeated exact amounts
	
	// Geographic patterns (bits 8-15)
	PatternCrossBorder        VelocityPatternFlags = 1 << 8  // International transactions
	PatternMultipleCountries  VelocityPatternFlags = 1 << 9  // Multiple countries today
	PatternUnusualLocation    VelocityPatternFlags = 1 << 10 // Outside normal area
	PatternVelocityTravel     VelocityPatternFlags = 1 << 11 // Impossible travel speed
	
	// Merchant patterns (bits 16-23)
	PatternHighRiskMerchant   VelocityPatternFlags = 1 << 16 // High-risk MCC
	PatternNewMerchant        VelocityPatternFlags = 1 << 17 // First-time merchant
	PatternMultipleMerchants  VelocityPatternFlags = 1 << 18 // Many merchants today
	PatternCashEquivalent     VelocityPatternFlags = 1 << 19 // Cash-like transactions
	
	// Temporal patterns (bits 24-31)
	PatternOffHours           VelocityPatternFlags = 1 << 24 // Outside normal hours
	PatternWeekend            VelocityPatternFlags = 1 << 25 // Weekend activity
	PatternHoliday            VelocityPatternFlags = 1 << 26 // Holiday activity
	PatternBurstActivity      VelocityPatternFlags = 1 << 27 // Sudden activity burst
)

// Default velocity preprocessor implementation
type DefaultVelocityPreprocessor struct {
	stateStore engine.StateStore
	cache      VelocityCache
	config     *VelocityConfig
	logger     *zap.Logger
}

// VelocityConfig contains configuration for velocity computation
type VelocityConfig struct {
	// Time windows for velocity tracking
	DailyWindow   time.Duration
	WeeklyWindow  time.Duration
	MonthlyWindow time.Duration
	
	// Performance settings
	CacheTimeout    time.Duration
	BatchSize       int
	ConcurrentLookups int
	
	// Pattern detection thresholds
	HighFrequencyThreshold    int32   // Transactions per hour
	LargeAmountThreshold      int64   // Amount in cents
	CrossBorderCooldown       time.Duration
	UnusualLocationRadius     float64 // Kilometers
}

// NewDefaultVelocityPreprocessor creates a velocity preprocessor
func NewDefaultVelocityPreprocessor(
	stateStore engine.StateStore,
	cache VelocityCache,
	config *VelocityConfig,
	logger *zap.Logger,
) *DefaultVelocityPreprocessor {
	if config == nil {
		config = &VelocityConfig{
			DailyWindow:               24 * time.Hour,
			WeeklyWindow:              7 * 24 * time.Hour,
			MonthlyWindow:             30 * 24 * time.Hour,
			CacheTimeout:              5 * time.Minute,
			BatchSize:                 50,
			ConcurrentLookups:         10,
			HighFrequencyThreshold:    10, // 10 txns/hour
			LargeAmountThreshold:      100000, // $1000
			CrossBorderCooldown:       1 * time.Hour,
			UnusualLocationRadius:     50.0, // 50km
		}
	}
	
	return &DefaultVelocityPreprocessor{
		stateStore: stateStore,
		cache:      cache,
		config:     config,
		logger:     logger,
	}
}

// ComputeHints calculates velocity hints based on the specified level
func (dvp *DefaultVelocityPreprocessor) ComputeHints(
	ctx context.Context,
	level VelocityHintsLevel,
	req *RawAuthRequest,
) (*VelocityHints, error) {
	
	tc, hasTimingContext := observ.FromContext(ctx)
	if hasTimingContext {
		stageName := fmt.Sprintf("velocity_hints_%s", level.String())
		tc.StartStage(stageName)
		defer tc.EndStage(stageName, nil)
	}
	
	switch level {
	case HintsNone:
		return &VelocityHints{}, nil // No computation for fast path
		
	case HintsBasic:
		return dvp.computeBasicHints(ctx, req)
		
	case HintsComplete:
		return dvp.computeCompleteHints(ctx, req)
		
	default:
		return nil, fmt.Errorf("unsupported hints level: %v", level)
	}
}

// computeBasicHints calculates essential velocity data for standard path
func (dvp *DefaultVelocityPreprocessor) computeBasicHints(
	ctx context.Context,
	req *RawAuthRequest,
) (*VelocityHints, error) {
	
	hints := &VelocityHints{}
	
	// Try cache first for performance
	cacheKey := fmt.Sprintf("daily:%d", req.PANTokenHash)
	if cachedData, found := dvp.cache.Get(cacheKey); found {
		dailyData := cachedData.(*DailyCacheData)
		hints.DailyCount = dailyData.Count
		hints.DailyAmountCents = dailyData.AmountCents
		hints.LastTransactionTime = dailyData.LastTransaction
	} else {
		// Cache miss - compute from state store
		dailyData, err := dvp.getDailyVelocity(ctx, req.PANTokenHash, req.RequestTime)
		if err != nil {
			dvp.logger.Warn("Failed to get daily velocity", zap.Error(err))
			// Continue with empty hints rather than fail
		} else {
			hints.DailyCount = dailyData.TransactionCount
			hints.DailyAmountCents = dailyData.TotalAmountCents
			hints.LastTransactionTime = dailyData.LastTransactionTime
			
			// Cache the result
			cacheData := &DailyCacheData{
				Count:           dailyData.TransactionCount,
				AmountCents:     dailyData.TotalAmountCents,
				LastTransaction: dailyData.LastTransactionTime,
			}
			dvp.cache.Set(cacheKey, cacheData, dvp.config.CacheTimeout)
		}
	}
	
	// Compute basic pattern flags
	hints.PatternFlags = dvp.computeBasicPatterns(req, hints)
	
	return hints, nil
}

// computeCompleteHints calculates comprehensive velocity data for complete path
func (dvp *DefaultVelocityPreprocessor) computeCompleteHints(
	ctx context.Context,
	req *RawAuthRequest,
) (*VelocityHints, error) {
	
	// Start with basic hints
	hints, err := dvp.computeBasicHints(ctx, req)
	if err != nil {
		return nil, err
	}
	
	// Add extended velocity data
	weeklyData, err := dvp.getWeeklyVelocity(ctx, req.PANTokenHash, req.RequestTime)
	if err != nil {
		dvp.logger.Warn("Failed to get weekly velocity", zap.Error(err))
	} else {
		hints.WeeklyCount = weeklyData.TransactionCount
		hints.WeeklyAmountCents = weeklyData.TotalAmountCents
	}
	
	monthlyData, err := dvp.getMonthlyVelocity(ctx, req.PANTokenHash, req.RequestTime)
	if err != nil {
		dvp.logger.Warn("Failed to get monthly velocity", zap.Error(err))
	} else {
		hints.MonthlyCount = monthlyData.TransactionCount
		hints.MonthlyAmountCents = monthlyData.TotalAmountCents
	}
	
	// Get last transaction details
	lastTxn, err := dvp.getLastTransaction(ctx, req.PANTokenHash)
	if err != nil {
		dvp.logger.Warn("Failed to get last transaction", zap.Error(err))
	} else if lastTxn != nil {
		hints.LastTransactionAmount = lastTxn.AmountCents
		hints.LastMerchantID = lastTxn.MerchantIDHash
	}
	
	// Compute advanced pattern flags
	hints.PatternFlags = dvp.computeAdvancedPatterns(req, hints)
	
	// Calculate risk indicators
	hints.SuspiciousPatterns = dvp.detectSuspiciousPatterns(ctx, req, hints)
	
	return hints, nil
}

// Pattern computation functions

func (dvp *DefaultVelocityPreprocessor) computeBasicPatterns(
	req *RawAuthRequest,
	hints *VelocityHints,
) VelocityPatternFlags {
	
	var flags VelocityPatternFlags
	
	// High frequency check
	if hints.DailyCount >= dvp.config.HighFrequencyThreshold {
		flags |= PatternHighFrequency
	}
	
	// Large amount check
	if req.AmountCents >= dvp.config.LargeAmountThreshold {
		flags |= PatternLargeAmounts
	}
	
	// Round amount check (ends in 00)
	if req.AmountCents%100 == 0 {
		flags |= PatternRoundAmounts
	}
	
	// Weekend check
	if req.RequestTime.Weekday() == time.Saturday || req.RequestTime.Weekday() == time.Sunday {
		flags |= PatternWeekend
	}
	
	// Off-hours check (before 6 AM or after 10 PM)
	hour := req.RequestTime.Hour()
	if hour < 6 || hour > 22 {
		flags |= PatternOffHours
	}
	
	return flags
}

func (dvp *DefaultVelocityPreprocessor) computeAdvancedPatterns(
	req *RawAuthRequest,
	hints *VelocityHints,
) VelocityPatternFlags {
	
	// Start with basic patterns
	flags := dvp.computeBasicPatterns(req, hints)
	
	// Repeat amount check (compare with last transaction)
	if hints.LastTransactionAmount == req.AmountCents {
		flags |= PatternRepeatAmounts
	}
	
	// Cross-border check (different countries)
	if req.CustomerRegion != req.MerchantRegion {
		flags |= PatternCrossBorder
		hints.CrossBorderCount++
	}
	
	// Multiple merchants check (based on daily activity)
	if hints.DailyCount > 5 && hints.DailyCount < hints.MonthlyCount/10 {
		flags |= PatternMultipleMerchants
	}
	
	// Burst activity check (many transactions in short time)
	if !hints.LastTransactionTime.IsZero() {
		timeSinceLastTxn := req.RequestTime.Sub(hints.LastTransactionTime)
		if timeSinceLastTxn < 5*time.Minute && hints.DailyCount >= 3 {
			flags |= PatternBurstActivity
		}
	}
	
	return flags
}

func (dvp *DefaultVelocityPreprocessor) detectSuspiciousPatterns(
	ctx context.Context,
	req *RawAuthRequest,
	hints *VelocityHints,
) uint32 {
	
	var suspicious uint32
	
	// Pattern 1: Rapid-fire transactions
	if hints.PatternFlags&PatternBurstActivity != 0 && hints.PatternFlags&PatternHighFrequency != 0 {
		suspicious |= 1 << 0
	}
	
	// Pattern 2: Cross-border shopping spree
	if hints.PatternFlags&PatternCrossBorder != 0 && hints.CrossBorderCount >= 3 {
		suspicious |= 1 << 1
	}
	
	// Pattern 3: Off-hours high-value transactions
	if hints.PatternFlags&PatternOffHours != 0 && hints.PatternFlags&PatternLargeAmounts != 0 {
		suspicious |= 1 << 2
	}
	
	// Pattern 4: Round amount pattern (potential testing)
	if hints.PatternFlags&PatternRoundAmounts != 0 && hints.DailyCount >= 5 {
		suspicious |= 1 << 3
	}
	
	return suspicious
}

// State store interaction functions

func (dvp *DefaultVelocityPreprocessor) getDailyVelocity(
	ctx context.Context,
	panTokenHash uint64,
	timestamp time.Time,
) (*VelocityData, error) {
	
	dayStart := time.Date(timestamp.Year(), timestamp.Month(), timestamp.Day(), 0, 0, 0, 0, timestamp.Location())
	key := fmt.Sprintf("daily_velocity:%d:%s", panTokenHash, dayStart.Format("2006-01-02"))
	
	data, err := dvp.stateStore.Get(ctx, []byte(key))
	if err != nil {
		// If not found, return empty velocity data
		return &VelocityData{
			TransactionCount:    0,
			TotalAmountCents:    0,
			LastTransactionTime: time.Time{},
		}, nil
	}
	
	return deserializeVelocityData(data)
}

func (dvp *DefaultVelocityPreprocessor) getWeeklyVelocity(
	ctx context.Context,
	panTokenHash uint64,
	timestamp time.Time,
) (*VelocityData, error) {
	
	// Get Monday of the current week
	weekStart := timestamp.AddDate(0, 0, -int(timestamp.Weekday())+1)
	weekStart = time.Date(weekStart.Year(), weekStart.Month(), weekStart.Day(), 0, 0, 0, 0, timestamp.Location())
	key := fmt.Sprintf("weekly_velocity:%d:%s", panTokenHash, weekStart.Format("2006-01-02"))
	
	data, err := dvp.stateStore.Get(ctx, []byte(key))
	if err != nil {
		return &VelocityData{}, nil
	}
	
	return deserializeVelocityData(data)
}

func (dvp *DefaultVelocityPreprocessor) getMonthlyVelocity(
	ctx context.Context,
	panTokenHash uint64,
	timestamp time.Time,
) (*VelocityData, error) {
	
	monthStart := time.Date(timestamp.Year(), timestamp.Month(), 1, 0, 0, 0, 0, timestamp.Location())
	key := fmt.Sprintf("monthly_velocity:%d:%s", panTokenHash, monthStart.Format("2006-01"))
	
	data, err := dvp.stateStore.Get(ctx, []byte(key))
	if err != nil {
		return &VelocityData{}, nil
	}
	
	return deserializeVelocityData(data)
}

func (dvp *DefaultVelocityPreprocessor) getLastTransaction(
	ctx context.Context,
	panTokenHash uint64,
) (*LastTransactionData, error) {
	
	key := fmt.Sprintf("last_txn:%d", panTokenHash)
	
	data, err := dvp.stateStore.Get(ctx, []byte(key))
	if err != nil {
		return nil, err
	}
	
	return deserializeLastTransactionData(data)
}

// PrewarmCache loads frequently accessed data into cache
func (dvp *DefaultVelocityPreprocessor) PrewarmCache(
	ctx context.Context,
	keys []VelocityKey,
) error {
	
	tc, hasTimingContext := observ.FromContext(ctx)
	if hasTimingContext {
		tc.StartStage("velocity_prewarm")
		defer tc.EndStage("velocity_prewarm", nil)
	}
	
	dvp.logger.Info("Prewarming velocity cache", zap.Int("key_count", len(keys)))
	
	// Process in batches for performance
	batchSize := dvp.config.BatchSize
	for i := 0; i < len(keys); i += batchSize {
		end := i + batchSize
		if end > len(keys) {
			end = len(keys)
		}
		
		batch := keys[i:end]
		if err := dvp.prewarmBatch(ctx, batch); err != nil {
			dvp.logger.Warn("Failed to prewarm batch", zap.Error(err), zap.Int("batch_start", i))
			// Continue with next batch
		}
	}
	
	return nil
}

func (dvp *DefaultVelocityPreprocessor) prewarmBatch(
	ctx context.Context,
	batch []VelocityKey,
) error {
	
	// Build batch lookup keys
	lookupKeys := make([][]byte, 0, len(batch)*3) // daily, weekly, monthly for each
	
	now := time.Now()
	for _, key := range batch {
		// Daily key
		dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		dailyKey := fmt.Sprintf("daily_velocity:%s:%s", key.PANToken, dayStart.Format("2006-01-02"))
		lookupKeys = append(lookupKeys, []byte(dailyKey))
		
		// Weekly key
		weekStart := now.AddDate(0, 0, -int(now.Weekday())+1)
		weekStart = time.Date(weekStart.Year(), weekStart.Month(), weekStart.Day(), 0, 0, 0, 0, now.Location())
		weeklyKey := fmt.Sprintf("weekly_velocity:%s:%s", key.PANToken, weekStart.Format("2006-01-02"))
		lookupKeys = append(lookupKeys, []byte(weeklyKey))
		
		// Monthly key
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		monthlyKey := fmt.Sprintf("monthly_velocity:%s:%s", key.PANToken, monthStart.Format("2006-01"))
		lookupKeys = append(lookupKeys, []byte(monthlyKey))
	}
	
	// Batch lookup from state store
	results, err := dvp.stateStore.GetBatch(ctx, lookupKeys)
	if err != nil {
		return fmt.Errorf("batch lookup failed: %w", err)
	}
	
	// Cache the results
	for key, data := range results {
		dvp.cache.Set(key, data, dvp.config.CacheTimeout)
	}
	
	return nil
}

// Health check implementation
func (dvp *DefaultVelocityPreprocessor) Health(ctx context.Context) error {
	// Check state store connectivity
	if err := dvp.stateStore.Health(ctx); err != nil {
		return fmt.Errorf("state store unhealthy: %w", err)
	}
	
	// Check cache health
	if err := dvp.cache.Health(ctx); err != nil {
		return fmt.Errorf("cache unhealthy: %w", err)
	}
	
	return nil
}

// Data structures

type VelocityKey struct {
	PANToken   string
	MerchantID string
	TimeWindow string
}

type VelocityData struct {
	TransactionCount    int32
	TotalAmountCents    int64
	LastTransactionTime time.Time
}

type LastTransactionData struct {
	AmountCents    int64
	MerchantIDHash uint64
	Timestamp      time.Time
}

type DailyCacheData struct {
	Count           int32
	AmountCents     int64
	LastTransaction time.Time
}

// Serialization helpers (simplified - would use protobuf in production)
func deserializeVelocityData(data []byte) (*VelocityData, error) {
	// Simplified deserialization - would use proper serialization in production
	return &VelocityData{}, nil
}

func deserializeLastTransactionData(data []byte) (*LastTransactionData, error) {
	// Simplified deserialization - would use proper serialization in production
	return &LastTransactionData{}, nil
}

// Cache interface
type VelocityCache interface {
	Get(key string) (interface{}, bool)
	Set(key string, value interface{}, ttl time.Duration)
	Health(ctx context.Context) error
}