package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"go.uber.org/zap"

	"github.com/instant-engine/payment-engine/internal/observ"
)

var (
	version   = "dev"
	buildTime = "unknown"
	gitCommit = "unknown"
)

// Config holds application configuration
type Config struct {
	Server struct {
		Port         int           `mapstructure:"port"`
		ReadTimeout  time.Duration `mapstructure:"read_timeout"`
		WriteTimeout time.Duration `mapstructure:"write_timeout"`
		IdleTimeout  time.Duration `mapstructure:"idle_timeout"`
	} `mapstructure:"server"`
	
	Engine struct {
		MaxConcurrentRequests int           `mapstructure:"max_concurrent_requests"`
		RequestTimeout        time.Duration `mapstructure:"request_timeout"`
		SLOTargetP99Us        int64         `mapstructure:"slo_target_p99_us"`
	} `mapstructure:"engine"`
	
	State struct {
		Backend  string `mapstructure:"backend"`
		DataPath string `mapstructure:"data_path"`
		CacheSize int   `mapstructure:"cache_size"`
	} `mapstructure:"state"`
	
	Observability struct {
		MetricsPort   int    `mapstructure:"metrics_port"`
		LogLevel      string `mapstructure:"log_level"`
		TracingURL    string `mapstructure:"tracing_url"`
		EnableProfile bool   `mapstructure:"enable_profile"`
	} `mapstructure:"observability"`
	
	Security struct {
		VaultAddress string `mapstructure:"vault_address"`
		VaultToken   string `mapstructure:"vault_token"`
		MTLSEnabled  bool   `mapstructure:"mtls_enabled"`
		TLSCertPath  string `mapstructure:"tls_cert_path"`
		TLSKeyPath   string `mapstructure:"tls_key_path"`
	} `mapstructure:"security"`
}

func main() {
	rootCmd := &cobra.Command{
		Use:   "payment-engine",
		Short: "Real-Time Payments Decision Engine",
		Long: `Ultra-fast payment authorization engine with ≤30ms p99 latency.
		
Provides APPROVE/DECLINE/REVIEW decisions using rules, ML, and velocity tracking
with idempotency, tamper-evident audit, and stage-level observability.`,
		Version: fmt.Sprintf("%s (built %s, commit %s)", version, buildTime, gitCommit),
		RunE:    runEngine,
	}
	
	// Configuration flags
	rootCmd.PersistentFlags().String("config", "", "config file path")
	rootCmd.PersistentFlags().String("log-level", "info", "log level (debug, info, warn, error)")
	rootCmd.PersistentFlags().Int("port", 8080, "server port")
	rootCmd.PersistentFlags().Int("metrics-port", 9090, "metrics server port")
	rootCmd.PersistentFlags().String("data-path", "./data", "state storage path")
	rootCmd.PersistentFlags().Bool("enable-pprof", false, "enable pprof profiling")
	
	// Bind flags to viper
	viper.BindPFlags(rootCmd.PersistentFlags())
	
	// Execute command
	if err := rootCmd.Execute(); err != nil {
		log.Fatal(err)
	}
}

func runEngine(cmd *cobra.Command, args []string) error {
	// Load configuration
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	
	// Initialize logger
	logger, err := initLogger(cfg.Observability.LogLevel)
	if err != nil {
		return fmt.Errorf("failed to initialize logger: %w", err)
	}
	defer logger.Sync()
	
	logger.Info("Starting Payment Decision Engine",
		zap.String("version", version),
		zap.String("build_time", buildTime),
		zap.String("git_commit", gitCommit),
		zap.Int("port", cfg.Server.Port),
		zap.Int64("slo_target_p99_us", cfg.Engine.SLOTargetP99Us),
	)
	
	// Create application context
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	
	// Initialize metrics server
	metricsServer := initMetricsServer(cfg.Observability.MetricsPort, logger)
	
	// Start metrics server
	go func() {
		logger.Info("Starting metrics server", zap.Int("port", cfg.Observability.MetricsPort))
		if err := metricsServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("Metrics server failed", zap.Error(err))
		}
	}()
	
	// Initialize main HTTP server with performance optimizations
	mainServer := initMainServer(cfg, logger)
	
	// Start main server
	go func() {
		logger.Info("Starting main server", zap.Int("port", cfg.Server.Port))
		if err := mainServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("Main server failed", zap.Error(err))
		}
	}()
	
	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	
	logger.Info("Shutting down servers...")
	
	// Graceful shutdown with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	
	// Shutdown servers
	if err := mainServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("Main server shutdown failed", zap.Error(err))
	}
	
	if err := metricsServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("Metrics server shutdown failed", zap.Error(err))
	}
	
	logger.Info("Shutdown complete")
	return nil
}

func loadConfig() (*Config, error) {
	cfg := &Config{}
	
	// Set defaults
	cfg.Server.Port = 8080
	cfg.Server.ReadTimeout = 10 * time.Second
	cfg.Server.WriteTimeout = 10 * time.Second  
	cfg.Server.IdleTimeout = 120 * time.Second
	
	cfg.Engine.MaxConcurrentRequests = 10000
	cfg.Engine.RequestTimeout = 25 * time.Millisecond // Leave 5ms buffer for SLO
	cfg.Engine.SLOTargetP99Us = 15000 // 15ms internal target
	
	cfg.State.Backend = "pebble"
	cfg.State.DataPath = "./data"
	cfg.State.CacheSize = 128 // MB
	
	cfg.Observability.MetricsPort = 9090
	cfg.Observability.LogLevel = "info"
	cfg.Observability.EnableProfile = false
	
	cfg.Security.MTLSEnabled = false
	
	// Load from config file if specified
	if configFile := viper.GetString("config"); configFile != "" {
		viper.SetConfigFile(configFile)
		if err := viper.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
	}
	
	// Load from environment variables
	viper.SetEnvPrefix("PAYMENT_ENGINE")
	viper.AutomaticEnv()
	
	// Unmarshal config
	if err := viper.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}
	
	return cfg, nil
}

func initLogger(level string) (*zap.Logger, error) {
	var config zap.Config
	
	if level == "debug" {
		config = zap.NewDevelopmentConfig()
	} else {
		config = zap.NewProductionConfig()
		// Optimize for performance - no sampling, no caller info
		config.Sampling = nil
		config.DisableCaller = true
		config.DisableStacktrace = true
	}
	
	// Set log level
	switch level {
	case "debug":
		config.Level = zap.NewAtomicLevelAt(zap.DebugLevel)
	case "info":
		config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
	case "warn":
		config.Level = zap.NewAtomicLevelAt(zap.WarnLevel)
	case "error":
		config.Level = zap.NewAtomicLevelAt(zap.ErrorLevel)
	default:
		config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
	}
	
	return config.Build()
}

func initMetricsServer(port int, logger *zap.Logger) *http.Server {
	mux := http.NewServeMux()
	
	// Prometheus metrics endpoint
	mux.Handle("/metrics", promhttp.Handler())
	
	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"healthy","service":"payment-engine-metrics"}`))
	})
	
	// Ready check endpoint
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json") 
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ready","service":"payment-engine-metrics"}`))
	})
	
	return &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: mux,
		// Optimize for metrics scraping
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

func initMainServer(cfg *Config, logger *zap.Logger) *http.Server {
	// Set Gin to release mode for production performance
	gin.SetMode(gin.ReleaseMode)
	
	// Create router with minimal middleware for performance
	router := gin.New()
	
	// Recovery middleware (essential)
	router.Use(gin.Recovery())
	
	// Custom logging middleware that integrates with structured logging
	router.Use(func(c *gin.Context) {
		start := time.Now()
		
		// Process request
		c.Next()
		
		// Log after request with performance metrics
		duration := time.Since(start)
		logger.Info("HTTP request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("duration", duration),
			zap.String("client_ip", c.ClientIP()),
			zap.String("user_agent", c.Request.UserAgent()),
		)
	})
	
	// Initialize timing middleware for all requests
	router.Use(func(c *gin.Context) {
		correlationID := c.GetHeader("X-Correlation-ID")
		if correlationID == "" {
			correlationID = fmt.Sprintf("req_%d", time.Now().UnixNano())
		}
		
		timingCtx := observ.NewTimingContext(correlationID)
		ctx := observ.WithTimingContext(c.Request.Context(), timingCtx)
		c.Request = c.Request.WithContext(ctx)
		
		c.Next()
		
		// Log timing summary
		totalDuration := timingCtx.Finish()
		timingCtx.LogSLOStatus(logger)
		
		c.Header("X-Processing-Time-Us", fmt.Sprintf("%d", totalDuration.Nanoseconds()/1000))
		c.Header("X-Correlation-ID", correlationID)
	})
	
	// API routes
	v1 := router.Group("/api/v1")
	{
		// Core decision endpoint (THE hot path)
		v1.POST("/authorize", handleAuthorize)
		
		// Health and readiness
		v1.GET("/health", handleHealth)
		v1.GET("/ready", handleReady)
		
		// Operational endpoints
		v1.GET("/metrics-summary", handleMetricsSummary)
		v1.GET("/slo-status", handleSLOStatus)
	}
	
	// Root health check
	router.GET("/health", handleHealth)
	
	return &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: router,
		// Performance tuning for high-throughput, low-latency
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1MB
	}
}

// Placeholder handlers - will be implemented in subsequent milestones
func handleAuthorize(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": "Authorization engine not yet implemented",
		"milestone": "M1",
		"message": "This endpoint will be implemented in the engine core milestone",
	})
}

func handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "healthy",
		"service": "payment-engine",
		"version": version,
		"build_time": buildTime,
		"git_commit": gitCommit,
	})
}

func handleReady(c *gin.Context) {
	// TODO: Check all component health in M1
	c.JSON(http.StatusOK, gin.H{
		"status": "ready",
		"service": "payment-engine",
		"components": map[string]string{
			"engine": "ready",
			"state": "pending", // Will be "ready" after M3
			"rules": "pending", // Will be "ready" after M2  
			"ml": "pending",    // Will be "ready" after M5
			"audit": "pending", // Will be "ready" after M8
		},
	})
}

func handleMetricsSummary(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "Metrics summary endpoint - will show SLO compliance dashboard",
		"prometheus_url": "http://localhost:9090/metrics",
		"grafana_url": "http://localhost:3000",
	})
}

func handleSLOStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"slo_targets": map[string]string{
			"total_p99": "15000μs (15ms internal target)",
			"adapter_p99": "5000μs", 
			"rules_p99": "500μs",
			"state_p99": "100μs",
			"ml_p99": "3000μs",
			"audit_p99": "1000μs",
		},
		"current_status": "Not yet implemented - will show real-time SLO compliance",
	})
}