package testutil

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/shopspring/decimal"
)

// TestDataManager provides realistic payment data generation for load testing
type TestDataManager struct {
	rng *rand.Rand
}

// NewTestDataManager creates a new test data manager with realistic distributions
func NewTestDataManager() *TestDataManager {
	return &TestDataManager{
		rng: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// GenerateAmount creates realistic payment amounts based on distribution
func (tdm *TestDataManager) GenerateAmount(largeAmountRate float64) decimal.Decimal {
	if tdm.rng.Float64() < largeAmountRate {
		// Large amounts: $1000-$50000 (5% of traffic)
		cents := tdm.rng.Int63n(4900000) + 100000 // $1000 to $50000
		return decimal.NewFromInt(cents).Div(decimal.NewFromInt(100))
	}

	// Typical distribution for payment amounts
	switch {
	case tdm.rng.Float64() < 0.40:
		// Small amounts: $1-$50 (40% of traffic)
		cents := tdm.rng.Int63n(4900) + 100 // $1 to $50
		return decimal.NewFromInt(cents).Div(decimal.NewFromInt(100))
		
	case tdm.rng.Float64() < 0.75:
		// Medium amounts: $50-$500 (35% of traffic)
		cents := tdm.rng.Int63n(45000) + 5000 // $50 to $500
		return decimal.NewFromInt(cents).Div(decimal.NewFromInt(100))
		
	default:
		// High amounts: $500-$1000 (20% of traffic)
		cents := tdm.rng.Int63n(50000) + 50000 // $500 to $1000
		return decimal.NewFromInt(cents).Div(decimal.NewFromInt(100))
	}
}

// GenerateCountryCode generates realistic country codes for cross-border testing
func (tdm *TestDataManager) GenerateCountryCode() string {
	// Common cross-border countries based on payment traffic patterns
	countries := []string{
		"CA", // Canada - 25%
		"GB", // UK - 20%
		"MX", // Mexico - 15%
		"AU", // Australia - 10%
		"DE", // Germany - 10%
		"FR", // France - 8%
		"JP", // Japan - 5%
		"BR", // Brazil - 4%
		"IN", // India - 3%
	}
	
	return countries[tdm.rng.Intn(len(countries))]
}

// GenerateCountryCodeNumeric generates numeric country codes for V2 protocol
func (tdm *TestDataManager) GenerateCountryCodeNumeric() uint32 {
	// Common numeric country codes
	countryCodes := []uint32{
		124, // Canada
		826, // United Kingdom
		484, // Mexico
		036, // Australia
		276, // Germany
		250, // France
		392, // Japan
		076, // Brazil
		356, // India
	}
	
	return countryCodes[tdm.rng.Intn(len(countryCodes))]
}

// GenerateDailyCount generates realistic daily transaction counts for velocity hints
func (tdm *TestDataManager) GenerateDailyCount() uint32 {
	// Realistic daily transaction patterns
	switch {
	case tdm.rng.Float64() < 0.60:
		// Light users: 1-5 transactions per day
		return uint32(tdm.rng.Intn(5) + 1)
		
	case tdm.rng.Float64() < 0.85:
		// Medium users: 6-20 transactions per day
		return uint32(tdm.rng.Intn(15) + 6)
		
	case tdm.rng.Float64() < 0.95:
		// Heavy users: 21-50 transactions per day
		return uint32(tdm.rng.Intn(30) + 21)
		
	default:
		// Power users: 51-200 transactions per day
		return uint32(tdm.rng.Intn(150) + 51)
	}
}

// GenerateDailyAmount generates realistic daily spending amounts for velocity hints
func (tdm *TestDataManager) GenerateDailyAmount() uint64 {
	// Daily spending patterns in cents
	switch {
	case tdm.rng.Float64() < 0.50:
		// Light spenders: $50-$500 per day
		return uint64(tdm.rng.Int63n(45000) + 5000)
		
	case tdm.rng.Float64() < 0.80:
		// Medium spenders: $500-$2000 per day
		return uint64(tdm.rng.Int63n(150000) + 50000)
		
	case tdm.rng.Float64() < 0.95:
		// Heavy spenders: $2000-$10000 per day
		return uint64(tdm.rng.Int63n(800000) + 200000)
		
	default:
		// High-value spenders: $10000+ per day
		return uint64(tdm.rng.Int63n(4000000) + 1000000)
	}
}

// GenerateMerchantID creates realistic merchant identifiers
func (tdm *TestDataManager) GenerateMerchantID() string {
	// Common merchant categories for realistic testing
	merchantTypes := []string{
		"RETAIL", "GROCERY", "GAS", "RESTAURANT", "HOTEL",
		"AIRLINE", "ECOMMERCE", "SUBSCRIPTION", "ATM", "PHARMACY",
	}
	
	merchantType := merchantTypes[tdm.rng.Intn(len(merchantTypes))]
	merchantNum := tdm.rng.Intn(999999) + 100000
	
	return fmt.Sprintf("%s_%06d", merchantType, merchantNum)
}

// GenerateMCC creates realistic merchant category codes
func (tdm *TestDataManager) GenerateMCC() string {
	// Common MCC codes based on payment volume
	mccCodes := []string{
		"5411", // Grocery stores - 15%
		"5812", // Eating places - 12%
		"5541", // Service stations - 10%
		"5311", // Department stores - 8%
		"4111", // Transportation - 7%
		"5999", // Miscellaneous retail - 7%
		"5732", // Electronics - 6%
		"7011", // Hotels/motels - 5%
		"5691", // Clothing - 5%
		"5943", // Stationery - 4%
		"8999", // Professional services - 21%
	}
	
	return mccCodes[tdm.rng.Intn(len(mccCodes))]
}

// GenerateCorrelationID creates unique correlation IDs for tracing
func (tdm *TestDataManager) GenerateCorrelationID(prefix string) string {
	timestamp := time.Now().UnixNano()
	random := tdm.rng.Int63n(999999)
	
	return fmt.Sprintf("%s-%d-%06d", prefix, timestamp, random)
}

// GenerateTokenizedPAN creates realistic tokenized PAN for testing
func (tdm *TestDataManager) GenerateTokenizedPAN() string {
	// Generate test token in realistic format
	// Real tokens would come from vault/HSM
	tokenPrefix := "TOK"
	tokenBody := fmt.Sprintf("%016d", tdm.rng.Int63n(9999999999999999))
	
	return fmt.Sprintf("%s_%s", tokenPrefix, tokenBody)
}

// PaymentDistribution represents traffic characteristics for specific scenarios
type PaymentDistribution struct {
	Name             string
	ApprovalRate     float64
	DeclineRate      float64
	ReviewRate       float64
	CrossBorderRate  float64
	LargeAmountRate  float64
	MobileRate       float64
	RetryRate        float64
}

// Common payment distributions for different testing scenarios
var (
	// NormalTrafficDistribution represents typical production traffic
	NormalTrafficDistribution = PaymentDistribution{
		Name:            "normal_traffic",
		ApprovalRate:    0.85,
		DeclineRate:     0.10,
		ReviewRate:      0.05,
		CrossBorderRate: 0.15,
		LargeAmountRate: 0.05,
		MobileRate:      0.60,
		RetryRate:       0.02,
	}
	
	// HighRiskTrafficDistribution simulates challenging scenarios
	HighRiskTrafficDistribution = PaymentDistribution{
		Name:            "high_risk_traffic",
		ApprovalRate:    0.70,
		DeclineRate:     0.20,
		ReviewRate:      0.10,
		CrossBorderRate: 0.35,
		LargeAmountRate: 0.15,
		MobileRate:      0.80,
		RetryRate:       0.08,
	}
	
	// LowRiskTrafficDistribution simulates ideal conditions
	LowRiskTrafficDistribution = PaymentDistribution{
		Name:            "low_risk_traffic",
		ApprovalRate:    0.95,
		DeclineRate:     0.04,
		ReviewRate:      0.01,
		CrossBorderRate: 0.05,
		LargeAmountRate: 0.02,
		MobileRate:      0.40,
		RetryRate:       0.001,
	}
)

// GenerateRealisticLoadProfile creates a load profile based on payment distribution
func (tdm *TestDataManager) GenerateRealisticLoadProfile(distribution PaymentDistribution, tps int, duration time.Duration) LoadProfile {
	// Generate protocol distribution based on maturity expectations
	v1Rate := 0.3  // 30% legacy clients
	v2FastRate := 0.4  // 40% optimized clients
	v2StandardRate := 0.25  // 25% standard clients  
	v2CompleteRate := 0.05  // 5% feature-rich clients
	
	// Adjust for high-performance scenarios
	if tps > 5000 {
		v1Rate = 0.2  // Fewer legacy clients in high-perf scenarios
		v2FastRate = 0.5  // More fast path usage
	}
	
	return LoadProfile{
		TPS:               tps,
		Duration:          duration,
		RampUpDuration:    duration / 10, // 10% of total for ramp-up
		ApprovalRate:      distribution.ApprovalRate,
		DeclineRate:       distribution.DeclineRate,
		ReviewRate:        distribution.ReviewRate,
		CrossBorderRate:   distribution.CrossBorderRate,
		LargeAmountRate:   distribution.LargeAmountRate,
		MobileRate:        distribution.MobileRate,
		RetryRate:         distribution.RetryRate,
		V1TraditionalRate: v1Rate,
		V2FastRate:        v2FastRate,
		V2StandardRate:    v2StandardRate,
		V2CompleteRate:    v2CompleteRate,
		ExpectedP99:       15 * time.Millisecond, // Default SLO
		SLOEnforcement:    true,
	}
}