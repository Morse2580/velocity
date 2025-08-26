-- Initialize payment engine database
-- This script sets up the initial database schema and indices

-- Create database if not exists (handled by docker-compose)
-- CREATE DATABASE IF NOT EXISTS payment_engine;

-- Set timezone and encoding
SET timezone TO 'UTC';

-- Create application schema for organization
CREATE SCHEMA IF NOT EXISTS payment_engine;
SET search_path TO payment_engine,public;

-- Create application user with limited privileges
DO
$do$
BEGIN
   IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'payment_engine_app') THEN
      CREATE ROLE payment_engine_app LOGIN PASSWORD 'payment_engine_app_pass';
   END IF;
END
$do$;

-- Grant necessary permissions
GRANT USAGE ON SCHEMA payment_engine TO payment_engine_app;
GRANT USAGE ON SCHEMA public TO payment_engine_app;

-- Create initial tables for metadata and anchoring
-- These support the audit trail and state management

-- Audit anchors table for hash chain anchoring
CREATE TABLE IF NOT EXISTS audit_anchors (
    id BIGSERIAL PRIMARY KEY,
    chain_id UUID NOT NULL,
    block_height BIGINT NOT NULL,
    anchor_hash VARCHAR(64) NOT NULL,
    previous_hash VARCHAR(64),
    transaction_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    
    CONSTRAINT audit_anchors_chain_height_unique UNIQUE (chain_id, block_height)
);

-- Create indices for audit anchors
CREATE INDEX IF NOT EXISTS idx_audit_anchors_chain_id ON audit_anchors (chain_id);
CREATE INDEX IF NOT EXISTS idx_audit_anchors_created_at ON audit_anchors (created_at);
CREATE INDEX IF NOT EXISTS idx_audit_anchors_block_height ON audit_anchors (block_height);

-- Transaction metadata table for correlation tracking
CREATE TABLE IF NOT EXISTS transaction_metadata (
    correlation_id UUID PRIMARY KEY,
    pan_token_hash VARCHAR(64) NOT NULL, -- Hash of tokenized PAN for privacy
    amount_cents BIGINT NOT NULL,
    currency_code CHAR(3) NOT NULL,
    merchant_id VARCHAR(100) NOT NULL,
    decision VARCHAR(10) NOT NULL CHECK (decision IN ('APPROVE', 'DECLINE', 'REVIEW')),
    reason_codes TEXT[],
    processing_time_us INTEGER NOT NULL,
    audit_trail_id UUID NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    
    -- Compliance and regulatory fields
    compliance_flags JSONB DEFAULT '{}',
    geographical_region VARCHAR(10),
    risk_score DECIMAL(5,4)
);

-- Create indices for transaction metadata
CREATE INDEX IF NOT EXISTS idx_transaction_metadata_pan_token_hash ON transaction_metadata (pan_token_hash);
CREATE INDEX IF NOT EXISTS idx_transaction_metadata_merchant_id ON transaction_metadata (merchant_id);
CREATE INDEX IF NOT EXISTS idx_transaction_metadata_created_at ON transaction_metadata (created_at);
CREATE INDEX IF NOT EXISTS idx_transaction_metadata_decision ON transaction_metadata (decision);
CREATE INDEX IF NOT EXISTS idx_transaction_metadata_audit_trail_id ON transaction_metadata (audit_trail_id);

-- Composite index for velocity queries
CREATE INDEX IF NOT EXISTS idx_transaction_metadata_velocity 
ON transaction_metadata (pan_token_hash, created_at) 
WHERE decision = 'APPROVE';

-- Rule execution metadata for compliance and audit
CREATE TABLE IF NOT EXISTS rule_execution_log (
    id BIGSERIAL PRIMARY KEY,
    correlation_id UUID NOT NULL REFERENCES transaction_metadata(correlation_id),
    rule_id VARCHAR(100) NOT NULL,
    rule_version VARCHAR(20) NOT NULL,
    matched BOOLEAN NOT NULL,
    score DECIMAL(10,6),
    execution_time_us INTEGER NOT NULL,
    rule_details JSONB DEFAULT '{}',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Create indices for rule execution log
CREATE INDEX IF NOT EXISTS idx_rule_execution_log_correlation_id ON rule_execution_log (correlation_id);
CREATE INDEX IF NOT EXISTS idx_rule_execution_log_rule_id ON rule_execution_log (rule_id);
CREATE INDEX IF NOT EXISTS idx_rule_execution_log_created_at ON rule_execution_log (created_at);

-- ML model execution log for model governance
CREATE TABLE IF NOT EXISTS ml_execution_log (
    id BIGSERIAL PRIMARY KEY,
    correlation_id UUID NOT NULL REFERENCES transaction_metadata(correlation_id),
    model_name VARCHAR(100) NOT NULL,
    model_version VARCHAR(20) NOT NULL,
    features JSONB NOT NULL,
    prediction_score DECIMAL(10,6) NOT NULL,
    execution_time_us INTEGER NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Create indices for ML execution log
CREATE INDEX IF NOT EXISTS idx_ml_execution_log_correlation_id ON ml_execution_log (correlation_id);
CREATE INDEX IF NOT EXISTS idx_ml_execution_log_model_name ON ml_execution_log (model_name);
CREATE INDEX IF NOT EXISTS idx_ml_execution_log_created_at ON ml_execution_log (created_at);

-- System health and performance tracking
CREATE TABLE IF NOT EXISTS system_metrics (
    id BIGSERIAL PRIMARY KEY,
    metric_name VARCHAR(100) NOT NULL,
    metric_value DECIMAL(15,6) NOT NULL,
    metric_unit VARCHAR(20),
    tags JSONB DEFAULT '{}',
    recorded_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Partition system_metrics by time for performance
-- Note: In production, implement proper partitioning strategy
CREATE INDEX IF NOT EXISTS idx_system_metrics_recorded_at ON system_metrics (recorded_at);
CREATE INDEX IF NOT EXISTS idx_system_metrics_name_time ON system_metrics (metric_name, recorded_at);

-- Grant permissions to application user
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA payment_engine TO payment_engine_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA payment_engine TO payment_engine_app;

-- Set default privileges for future objects
ALTER DEFAULT PRIVILEGES IN SCHEMA payment_engine 
GRANT SELECT, INSERT, UPDATE ON TABLES TO payment_engine_app;

ALTER DEFAULT PRIVILEGES IN SCHEMA payment_engine 
GRANT USAGE, SELECT ON SEQUENCES TO payment_engine_app;

-- Create views for common queries
CREATE OR REPLACE VIEW transaction_summary AS
SELECT 
    correlation_id,
    pan_token_hash,
    amount_cents,
    currency_code,
    merchant_id,
    decision,
    reason_codes,
    processing_time_us,
    risk_score,
    created_at
FROM transaction_metadata;

-- Performance monitoring view
CREATE OR REPLACE VIEW performance_metrics AS
SELECT 
    DATE_TRUNC('minute', created_at) as time_bucket,
    decision,
    COUNT(*) as transaction_count,
    AVG(processing_time_us) as avg_processing_time_us,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY processing_time_us) as p95_processing_time_us,
    PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY processing_time_us) as p99_processing_time_us,
    MAX(processing_time_us) as max_processing_time_us
FROM transaction_metadata 
WHERE created_at >= CURRENT_TIMESTAMP - INTERVAL '24 hours'
GROUP BY time_bucket, decision
ORDER BY time_bucket DESC;

-- Grant view access
GRANT SELECT ON transaction_summary TO payment_engine_app;
GRANT SELECT ON performance_metrics TO payment_engine_app;

-- Insert initial system configuration
INSERT INTO system_metrics (metric_name, metric_value, metric_unit, tags) VALUES 
('database_schema_version', 1.0, 'version', '{"component": "schema", "environment": "development"}'),
('initialization_timestamp', EXTRACT(EPOCH FROM CURRENT_TIMESTAMP), 'unix_timestamp', '{"event": "database_init"}')
ON CONFLICT DO NOTHING;

-- Database maintenance function for cleanup
CREATE OR REPLACE FUNCTION cleanup_old_metrics()
RETURNS INTEGER AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    -- Clean up system_metrics older than 30 days
    DELETE FROM system_metrics 
    WHERE recorded_at < CURRENT_TIMESTAMP - INTERVAL '30 days';
    
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    
    -- Log cleanup
    INSERT INTO system_metrics (metric_name, metric_value, metric_unit, tags)
    VALUES ('cleanup_deleted_metrics', deleted_count, 'count', '{"operation": "cleanup"}');
    
    RETURN deleted_count;
END;
$$ LANGUAGE plpgsql;

-- Create cleanup job (to be scheduled externally)
COMMENT ON FUNCTION cleanup_old_metrics() IS 'Cleanup function for old system metrics - schedule externally';

COMMIT;