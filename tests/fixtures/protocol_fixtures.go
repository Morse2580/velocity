package fixtures

import (
	"time"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/timestamppb"

	paymentv1 "github.com/instant-engine/payment-engine/api/gen/payment/v1"
	paymentv2 "github.com/instant-engine/payment-engine/api/gen/payment/v2"
)

// DeploymentProfile represents different deployment environments
type DeploymentProfile int

const (
	ProfileOnPrem DeploymentProfile = iota
	ProfileColo
	ProfileCloudAdjacent
)

func (p DeploymentProfile) String() string {
	switch p {
	case ProfileOnPrem:
		return "onprem"
	case ProfileColo:
		return "colo"
	case ProfileCloudAdjacent:
		return "cloud_adjacent"
	default:
		return "unknown"
	}
}

// LoadV1AuthRequest creates a realistic V1 request for the specified profile
func LoadV1AuthRequest(profile DeploymentProfile) *paymentv1.AuthRequest {
	baseReq := &paymentv1.AuthRequest{
		CorrelationId: "550e8400-e29b-41d4-a716-446655440000",
		PanToken:      "tok_visa_4242424242424242_enc_base64_encoded_token_string",
		Amount:        "125.67", // Decimal string
		CurrencyCode:  "USD",
		
		Merchant: &paymentv1.MerchantInfo{
			MerchantId:           "MERCH_STARBUCKS_UNION_SQUARE_SF",
			TerminalId:           "TERM_POS_001_REGISTER_3",
			MerchantName:         "Starbucks Coffee - Union Square",
			MerchantCategoryCode: "5814", // Fast food restaurants
			Industry:             "Food and Beverage - Coffee Shops",
			Phone:                "+1-415-555-0123",
			Email:                "unionsquare@starbucks.com",
		},
		
		Location: &paymentv1.LocationInfo{
			Latitude:     "37.7879", // San Francisco Union Square
			Longitude:    "-122.4075",
			CountryCode:  "US",
			Region:       "CA",
			City:         "San Francisco",
			PostalCode:   "94108",
			AddressLine1: "170 O'Farrell St",
			AddressLine2: "Ground Floor",
		},
		
		TransactionType: "PURCHASE",
		Channel:         "POS",
		Timestamp:       timestamppb.New(time.Now()),
		
		Tags: []string{
			"contactless",
			"rewards_eligible", 
			"mobile_order",
			"loyalty_member_gold",
		},
		
		Metadata: map[string]string{
			"device_fingerprint":    "fp_1a2b3c4d5e6f7g8h9i0j",
			"app_version":          "mobile_app_v2.15.3",
			"session_id":           "sess_abcdefghijklmnop1234567890",
			"risk_session_id":      "risk_sess_xyz789abc123def456",
			"customer_segment":     "premium",
			"preferred_language":   "en-US",
			"timezone":            "America/Los_Angeles",
			"ip_geolocation":      "San Francisco, CA, US",
		},
		
		CustomFields: []*paymentv1.CustomField{
			{
				Name:  "loyalty_points_balance",
				Value: "2847",
				Type:  "integer",
			},
			{
				Name:  "preferred_store_location",
				Value: "union_square_sf",
				Type:  "string",
			},
			{
				Name:  "customer_lifetime_value",
				Value: "1247.89",
				Type:  "decimal",
			},
		},
	}

	// Profile-specific customizations
	switch profile {
	case ProfileOnPrem:
		// On-premises: Higher transaction volumes, more metadata
		baseReq.Metadata["deployment_type"] = "on_premises"
		baseReq.Metadata["datacenter"] = "primary_dc_rack_a"
		baseReq.Metadata["compliance_level"] = "pci_dss_level_1"
		baseReq.Tags = append(baseReq.Tags, "high_volume", "enterprise")
		
	case ProfileColo:
		// Colocation: Cross-connect optimized
		baseReq.Metadata["deployment_type"] = "colocation"
		baseReq.Metadata["cross_connect"] = "private_network_1ms_latency"
		baseReq.Metadata["facility"] = "equinix_sv1"
		baseReq.Tags = append(baseReq.Tags, "low_latency", "cross_connect")
		
	case ProfileCloudAdjacent:
		// Cloud: Standard cloud deployment
		baseReq.Metadata["deployment_type"] = "cloud_adjacent"
		baseReq.Metadata["cloud_region"] = "us-east-1a"
		baseReq.Metadata["availability_zone"] = "single_az"
		baseReq.Tags = append(baseReq.Tags, "cloud_native", "aws")
	}

	return baseReq
}

// LoadV2FastAuthRequest creates an optimized V2 fast request
func LoadV2FastAuthRequest(profile DeploymentProfile) *paymentv2.FastAuthRequest {
	now := time.Now()
	
	req := &paymentv2.FastAuthRequest{
		// 96-byte optimized design
		CorrelationId:     uint64(now.UnixNano()), // Unique nanosecond timestamp
		PanTokenHash:      0x1a2b3c4d5e6f7g8h,     // Hashed PAN token
		AmountCents:       12567,                   // $125.67 in cents
		CurrencyCode:      840,                     // USD ISO 4217 numeric code
		Mcc:               5814,                    // Fast food restaurants MCC
		MerchantIdHash:    0x9a8b7c6d5e4f3g2h,     // Hashed merchant ID
		TerminalId:        1001,                    // Terminal identifier
		CountryCode:       840,                     // US ISO 3166-1 numeric
		LatitudeE7:        377879000,               // 37.7879 * 10^7
		LongitudeE7:       -1224075000,             // -122.4075 * 10^7
		PostalCodeHash:    0x94108,                 // Hashed postal code
		RequestTimeNanos:  now.UnixNano(),
		ChannelType:       uint32(paymentv2.ChannelType_CHANNEL_POS),
		TransactionType:   uint32(paymentv2.TransactionType_TRANSACTION_PURCHASE),
		
		// Velocity hints (pre-computed to avoid state lookups)
		DailyCountHint:   7,    // 7 transactions today
		DailyAmountHint:  48375, // $483.75 spent today in cents
		VelocityFlags:    computeVelocityFlags(profile),
	}

	return req
}

// LoadV2AuthRequest creates a balanced V2 standard request
func LoadV2AuthRequest(profile DeploymentProfile) *paymentv2.AuthRequest {
	now := time.Now()
	
	req := &paymentv2.AuthRequest{
		// Core optimized fields
		CorrelationId:     uint64(now.UnixNano()),
		PanTokenHash:      0x1a2b3c4d5e6f7g8h,
		AmountCents:       12567,
		CurrencyCode:      840, // USD
		Mcc:               5814,
		MerchantIdHash:    0x9a8b7c6d5e4f3g2h,
		TerminalId:        1001,
		
		// Some string fields for flexibility
		MerchantName:      "Starbucks Coffee - Union Square",
		City:              "San Francisco",
		
		// Optimized geographic
		CountryCode:       840,
		LatitudeE7:        377879000,
		LongitudeE7:       -1224075000,
		
		RequestTimeNanos:  now.UnixNano(),
		ChannelType:       paymentv2.ChannelType_CHANNEL_POS,
		TransactionType:   paymentv2.TransactionType_TRANSACTION_PURCHASE,
		
		// Velocity hints
		VelocityHints: &paymentv2.VelocityHints{
			DailyCount:       7,
			DailyAmountCents: 48375,
			WeeklyCount:      23,
			WeeklyAmountCents: 156289,
			PatternFlags:     computeVelocityFlags(profile),
		},
		
		// Feature flags instead of strings
		FeatureFlags: []uint32{
			0x00000001, // Contactless enabled
			0x00000002, // Rewards eligible
			0x00000004, // Mobile order
			0x00000008, // Loyalty member
		},
	}

	return req
}

// LoadV2CompleteAuthRequest creates a full-featured V2 complete request  
func LoadV2CompleteAuthRequest(profile DeploymentProfile) *paymentv2.CompleteAuthRequest {
	now := time.Now()
	
	req := &paymentv2.CompleteAuthRequest{
		CorrelationId:   "550e8400-e29b-41d4-a716-446655440000",
		PanToken:        "tok_visa_4242424242424242_enc_base64_encoded_token_string",
		Amount:          "125.67",
		CurrencyCode:    "USD",
		TransactionType: "PURCHASE", 
		Channel:         "POS",
		TimestampNanos:  now.UnixNano(),
		
		Tags: []string{
			"contactless",
			"rewards_eligible",
			"mobile_order", 
			"loyalty_member_gold",
		},
		
		Metadata: map[string]string{
			"device_fingerprint":  "fp_1a2b3c4d5e6f7g8h9i0j",
			"app_version":        "mobile_app_v2.15.3",
			"session_id":         "sess_abcdefghijklmnop1234567890",
			"customer_segment":   "premium",
			"deployment_type":    profile.String(),
		},
		
		Merchant: &paymentv2.CompleteMerchantInfo{
			MerchantId:           "MERCH_STARBUCKS_UNION_SQUARE_SF",
			TerminalId:           "TERM_POS_001_REGISTER_3",
			MerchantName:         "Starbucks Coffee - Union Square",
			MerchantCategoryCode: "5814",
			Industry:             "Food and Beverage - Coffee Shops",
			Phone:                "+1-415-555-0123",
			Email:                "unionsquare@starbucks.com",
		},
		
		Location: &paymentv2.CompleteLocationInfo{
			Latitude:     "37.7879",
			Longitude:    "-122.4075",
			CountryCode:  "US",
			Region:       "CA", 
			City:         "San Francisco",
			PostalCode:   "94108",
			AddressLine1: "170 O'Farrell St",
		},
		
		CustomFields: []*paymentv2.CustomField{
			{
				Name:  "loyalty_points_balance",
				Value: "2847",
				Type:  "integer",
			},
		},
		
		RiskContext: &paymentv2.RiskContext{
			RiskIndicators: []string{"new_device", "unusual_hours"},
			RiskProfile:    "medium",
			RiskAttributes: map[string]string{
				"device_trust_score": "0.75",
				"behavioral_score":   "0.82",
			},
		},
	}

	// Profile-specific enhancements
	switch profile {
	case ProfileOnPrem:
		req.ComplianceContext = &paymentv2.ComplianceContext{
			Regulations: []string{"PCI_DSS", "SOX", "GDPR"},
			ComplianceData: map[string]string{
				"audit_level": "enterprise",
				"retention_policy": "7_years",
			},
			RequiresEnhancedDueDiligence: true,
		}
		
	case ProfileColo:
		req.Metadata["cross_connect_latency"] = "0.8ms"
		req.Metadata["facility_certification"] = "tier_3_plus"
		
	case ProfileCloudAdjacent:
		req.Metadata["cloud_provider"] = "aws"
		req.Metadata["region"] = "us-east-1"
		req.Metadata["availability_zone"] = "us-east-1a"
	}

	return req
}

// Helper functions

func computeVelocityFlags(profile DeploymentProfile) uint32 {
	var flags uint32
	
	// Base patterns
	flags |= 0x00000001 // ContactlessPayment
	flags |= 0x00000002 // RewardsEligible
	flags |= 0x00000004 // MobileOrder
	
	// Profile-specific patterns
	switch profile {
	case ProfileOnPrem:
		flags |= 0x00000008 // HighVolume
		flags |= 0x00000010 // Enterprise
		
	case ProfileColo:
		flags |= 0x00000020 // LowLatency
		flags |= 0x00000040 // CrossConnect
		
	case ProfileCloudAdjacent:
		flags |= 0x00000080 // CloudNative
		flags |= 0x00000100 // AutoScaling
	}
	
	return flags
}

// LoadISO8583Message creates a realistic ISO 8583 message for adapter testing
func LoadISO8583Message(profile DeploymentProfile) []byte {
	// Simplified ISO 8583 message representation
	// In production, this would be a proper ISO 8583 encoded message
	switch profile {
	case ProfileOnPrem:
		return []byte{
			0x12, 0x00, // MTI: 1200 (authorization request)
			0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, // Bitmap
			// Field data would follow...
			0x31, 0x36, 0x34, 0x32, 0x34, 0x32, 0x34, 0x32, // PAN: 4242424242424242 (BCD)
			0x00, 0x00, 0x12, 0x56, // Amount: $125.67 (BCD)
			0x08, 0x40, // Currency: USD (840)
			// Additional fields...
		}
		
	case ProfileColo:
		return []byte{
			0x12, 0x00, // MTI: 1200
			0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, // Bitmap
			0x31, 0x36, 0x35, 0x37, 0x33, 0x35, 0x37, 0x33, // Different PAN
			0x00, 0x00, 0x08, 0x95, // Amount: $89.50
			0x08, 0x40, // Currency: USD
		}
		
	case ProfileCloudAdjacent:
		return []byte{
			0x12, 0x00, // MTI: 1200
			0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, // Bitmap  
			0x31, 0x36, 0x34, 0x31, 0x31, 0x31, 0x31, 0x31, // Cloud test PAN
			0x00, 0x00, 0x15, 0x75, // Amount: $157.50
			0x08, 0x40, // Currency: USD
		}
	}
	
	return nil
}

// LoadHTTPRequestBody creates HTTP request JSON for adapter testing
func LoadHTTPRequestBody(profile DeploymentProfile) []byte {
	switch profile {
	case ProfileOnPrem:
		return []byte(`{
			"correlation_id": "550e8400-e29b-41d4-a716-446655440000",
			"pan_token": "tok_visa_4242424242424242_enc",
			"amount": "125.67",
			"currency": "USD",
			"merchant": {
				"id": "MERCH_STARBUCKS_ENTERPRISE",
				"name": "Starbucks Coffee - Enterprise Location",
				"mcc": "5814"
			},
			"location": {
				"latitude": 37.7879,
				"longitude": -122.4075,
				"country": "US"
			},
			"metadata": {
				"deployment": "on_premises",
				"high_volume": true,
				"compliance_level": "enterprise"
			}
		}`)
		
	case ProfileColo:
		return []byte(`{
			"correlation_id": "550e8400-e29b-41d4-a716-446655440001",
			"pan_token": "tok_visa_5735573557355735_enc",
			"amount": "89.50",
			"currency": "USD",
			"merchant": {
				"id": "MERCH_CAFE_COLO",
				"name": "Downtown Cafe - Colo Facility",
				"mcc": "5814"
			},
			"location": {
				"latitude": 40.7589,
				"longitude": -73.9851,
				"country": "US"
			},
			"metadata": {
				"deployment": "colocation",
				"cross_connect": true,
				"latency_optimized": true
			}
		}`)
		
	case ProfileCloudAdjacent:
		return []byte(`{
			"correlation_id": "550e8400-e29b-41d4-a716-446655440002",
			"pan_token": "tok_visa_4111111111111111_enc",
			"amount": "157.50",
			"currency": "USD", 
			"merchant": {
				"id": "MERCH_RESTAURANT_CLOUD",
				"name": "Cloud Kitchen - Delivery",
				"mcc": "5812"
			},
			"location": {
				"latitude": 47.6062,
				"longitude": -122.3321,
				"country": "US"
			},
			"metadata": {
				"deployment": "cloud_adjacent",
				"region": "us-west-2",
				"auto_scaling": true
			}
		}`)
	}
	
	return nil
}

// NewTestLogger creates a logger for testing
func NewTestLogger() *zap.Logger {
	config := zap.NewDevelopmentConfig()
	config.Level = zap.NewAtomicLevelAt(zap.WarnLevel) // Quiet during tests
	logger, _ := config.Build()
	return logger
}

// Performance test data generators

// GenerateHighVolumeRequests creates multiple requests for load testing
func GenerateHighVolumeRequests(profile DeploymentProfile, count int) []*paymentv2.FastAuthRequest {
	requests := make([]*paymentv2.FastAuthRequest, count)
	
	for i := 0; i < count; i++ {
		req := LoadV2FastAuthRequest(profile)
		// Vary the correlation ID and some fields
		req.CorrelationId = uint64(time.Now().UnixNano() + int64(i))
		req.AmountCents = int64(1000 + (i%50)*100) // Vary amounts
		req.MerchantIdHash = req.MerchantIdHash + uint64(i%10) // Vary merchants
		requests[i] = req
	}
	
	return requests
}

// GenerateVariedRequests creates requests with different characteristics
func GenerateVariedRequests(profile DeploymentProfile) []*paymentv2.FastAuthRequest {
	baseReq := LoadV2FastAuthRequest(profile)
	
	return []*paymentv2.FastAuthRequest{
		// Small transaction
		{
			CorrelationId:    baseReq.CorrelationId + 1,
			PanTokenHash:     baseReq.PanTokenHash,
			AmountCents:      375, // $3.75
			CurrencyCode:     baseReq.CurrencyCode,
			Mcc:              5814,
			MerchantIdHash:   baseReq.MerchantIdHash,
			TerminalId:       baseReq.TerminalId,
			CountryCode:      baseReq.CountryCode,
			RequestTimeNanos: baseReq.RequestTimeNanos,
			ChannelType:      baseReq.ChannelType,
			TransactionType:  baseReq.TransactionType,
			DailyCountHint:   3,
			DailyAmountHint:  1250,
		},
		// Large transaction
		{
			CorrelationId:    baseReq.CorrelationId + 2,
			PanTokenHash:     baseReq.PanTokenHash,
			AmountCents:      250000, // $2,500.00
			CurrencyCode:     baseReq.CurrencyCode,
			Mcc:              5732, // Electronics stores
			MerchantIdHash:   baseReq.MerchantIdHash + 1,
			TerminalId:       baseReq.TerminalId,
			CountryCode:      baseReq.CountryCode,
			RequestTimeNanos: baseReq.RequestTimeNanos,
			ChannelType:      uint32(paymentv2.ChannelType_CHANNEL_ONLINE),
			TransactionType:  baseReq.TransactionType,
			DailyCountHint:   1,
			DailyAmountHint:  250000,
		},
		// International transaction
		{
			CorrelationId:    baseReq.CorrelationId + 3,
			PanTokenHash:     baseReq.PanTokenHash,
			AmountCents:      8950, // $89.50
			CurrencyCode:     978,  // EUR
			Mcc:              5814,
			MerchantIdHash:   baseReq.MerchantIdHash + 2,
			TerminalId:       baseReq.TerminalId,
			CountryCode:      276, // Germany
			LatitudeE7:       523700000, // Berlin
			LongitudeE7:      133900000,
			RequestTimeNanos: baseReq.RequestTimeNanos,
			ChannelType:      baseReq.ChannelType,
			TransactionType:  baseReq.TransactionType,
			DailyCountHint:   1,
			DailyAmountHint:  8950,
			VelocityFlags:    baseReq.VelocityFlags | 0x00000200, // CrossBorder flag
		},
	}
}