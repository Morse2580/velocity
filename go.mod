module github.com/instant-engine/payment-engine

go 1.22.0

require (
	// Core dependencies for ultra-low latency
	github.com/cockroachdb/pebble v1.1.0 // Embedded KV store
	github.com/prometheus/client_golang v1.18.0 // Metrics
	github.com/opentracing/opentracing-go v1.2.0 // Distributed tracing
	github.com/uber/jaeger-client-go v2.30.0+incompatible // Tracing implementation
	
	// Payment processing
	github.com/moov-io/iso8583 v0.21.2 // ISO 8583 message parsing
	github.com/shopspring/decimal v1.3.1 // Precise monetary calculations
	
	// ML inference
	github.com/yalue/onnxruntime_go v1.11.0 // ONNX runtime for Go
	
	// Messaging and streaming
	github.com/twmb/franz-go v1.15.4 // High-performance Kafka client
	github.com/twmb/franz-go/pkg/kadm v1.10.0 // Kafka admin
	
	// Security and cryptography
	github.com/hashicorp/vault/api v1.10.0 // Vault client
	github.com/golang-jwt/jwt/v5 v5.2.0 // JWT handling
	
	// HTTP and gRPC
	github.com/gin-gonic/gin v1.9.1 // HTTP router
	github.com/grpc-ecosystem/go-grpc-prometheus v1.2.0 // gRPC metrics
	google.golang.org/grpc v1.60.1 // gRPC
	google.golang.org/protobuf v1.32.0 // Protocol buffers
	
	// Configuration and utilities
	github.com/spf13/viper v1.18.2 // Configuration management
	github.com/spf13/cobra v1.8.0 // CLI framework
	go.uber.org/zap v1.26.0 // Structured logging
	go.uber.org/multierr v1.11.0 // Error handling
	
	// Performance and memory optimization
	github.com/valyala/bytebufferpool v1.0.0 // Buffer pooling
	github.com/valyala/fasthttp v1.51.0 // High-performance HTTP
	
	// Testing and development
	github.com/stretchr/testify v1.8.4 // Testing framework
	github.com/golang/mock v1.6.0 // Mock generation
)

require (
	// Indirect dependencies (managed automatically)
	github.com/DataDog/zstd v1.5.5 // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/bytedance/sonic v1.9.1 // indirect
	github.com/cenkalti/backoff/v3 v3.0.0 // indirect
	github.com/cespare/xxhash/v2 v2.2.0 // indirect
	github.com/chenzhuoyu/base64x v0.0.0-20221115062448-fe3a3abad311 // indirect
	github.com/cockroachdb/errors v1.11.1 // indirect
	github.com/cockroachdb/logtags v0.0.0-20230118201751-21c54148d20b // indirect
	github.com/cockroachdb/redact v1.1.5 // indirect
	github.com/cockroachdb/tokenbucket v0.0.0-20230807174530-cc333fc44b06 // indirect
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/fsnotify/fsnotify v1.7.0 // indirect
	github.com/gabriel-vasile/mimetype v1.4.2 // indirect
	github.com/getsentry/sentry-go v0.25.0 // indirect
	github.com/gin-contrib/sse v0.1.0 // indirect
	github.com/go-playground/locales v0.14.1 // indirect
	github.com/go-playground/universal-translator v0.18.1 // indirect
	github.com/go-playground/validator/v10 v10.14.0 // indirect
	github.com/goccy/go-json v0.10.2 // indirect
	github.com/gogo/protobuf v1.3.2 // indirect
	github.com/golang/snappy v0.0.4 // indirect
	github.com/hashicorp/errwrap v1.1.0 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/hashicorp/go-multierror v1.1.1 // indirect
	github.com/hashicorp/go-retryablehttp v0.7.5 // indirect
	github.com/hashicorp/go-rootcerts v1.0.2 // indirect
	github.com/hashicorp/go-secure-stdlib/parseutil v0.1.6 // indirect
	github.com/hashicorp/go-secure-stdlib/strutil v0.1.2 // indirect
	github.com/hashicorp/go-sockaddr v1.0.2 // indirect
	github.com/hashicorp/hcl v1.0.0 // indirect
	github.com/json-iterator/go v1.1.12 // indirect
	github.com/klauspost/compress v1.17.4 // indirect
	github.com/klauspost/cpuid/v2 v2.2.4 // indirect
	github.com/kr/pretty v0.3.1 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/leodido/go-urn v1.2.4 // indirect
	github.com/magiconair/properties v1.8.7 // indirect
	github.com/mattn/go-isatty v0.0.19 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/mitchellh/mapstructure v1.5.0 // indirect
	github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd // indirect
	github.com/modern-go/reflect2 v1.0.2 // indirect
	github.com/pelletier/go-toml/v2 v2.1.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.21 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	github.com/prometheus/client_model v0.5.0 // indirect
	github.com/prometheus/common v0.45.0 // indirect
	github.com/prometheus/procfs v0.12.0 // indirect
	github.com/rogpeppe/go-internal v1.11.0 // indirect
	github.com/ryanuber/go-glob v1.0.0 // indirect
	github.com/spf13/afero v1.11.0 // indirect
	github.com/spf13/cast v1.6.0 // indirect
	github.com/spf13/jwalterweatherman v1.1.0 // indirect
	github.com/spf13/pflag v1.0.5 // indirect
	github.com/subosito/gotenv v1.6.0 // indirect
	github.com/twitchyliquid64/golang-asm v0.15.1 // indirect
	github.com/uber/jaeger-lib v2.4.1+incompatible // indirect
	github.com/ugorji/go/codec v1.2.11 // indirect
	github.com/valyala/fastrand v1.1.0 // indirect
	go.uber.org/atomic v1.11.0 // indirect
	golang.org/x/arch v0.3.0 // indirect
	golang.org/x/crypto v0.18.0 // indirect
	golang.org/x/exp v0.0.0-20231127185646-65229373498e // indirect
	golang.org/x/net v0.20.0 // indirect
	golang.org/x/sys v0.16.0 // indirect
	golang.org/x/text v0.14.0 // indirect
	golang.org/x/time v0.5.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20240108191215-35c7eff3a6b1 // indirect
	gopkg.in/ini.v1 v1.67.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)