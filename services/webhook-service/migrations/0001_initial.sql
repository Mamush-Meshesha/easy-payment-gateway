-- webhook-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS attempts (
    id uuid NOT NULL,
    delivery_id uuid NOT NULL,
    attempt_number bigint NOT NULL,
    started_at timestamp with time zone NOT NULL,
    completed_at timestamp with time zone,
    http_status bigint,
    response_time_ms bigint,
    error_code character varying(50),
    error_message text,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS deliveries (
    id uuid NOT NULL,
    environment character varying(10) DEFAULT 'LIVE'::character varying NOT NULL,
    event_type character varying(100) NOT NULL,
    event_version bigint DEFAULT 1 NOT NULL,
    payment_id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    url character varying(255) NOT NULL,
    payload jsonb NOT NULL,
    status character varying(20) NOT NULL,
    attempt_count bigint DEFAULT 0 NOT NULL,
    next_retry_at timestamp with time zone,
    locked_at timestamp with time zone,
    locked_by character varying(255),
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    last_error text
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'attempts_pkey' AND conrelid = 'attempts'::regclass
    ) THEN
        ALTER TABLE attempts ADD CONSTRAINT attempts_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'deliveries_pkey' AND conrelid = 'deliveries'::regclass
    ) THEN
        ALTER TABLE deliveries ADD CONSTRAINT deliveries_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_webhook_attempts_delivery_id ON attempts USING btree (delivery_id);
