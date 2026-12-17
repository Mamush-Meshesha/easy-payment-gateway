-- fx-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS corridor_fx_spreads (
    corridor_id character varying(36) NOT NULL,
    source_currency character varying(3) NOT NULL,
    target_currency character varying(3) NOT NULL,
    spread_bps bigint NOT NULL,
    min_margin bigint NOT NULL,
    max_margin bigint NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS fx_position_limits (
    environment character varying(4) NOT NULL,
    currency character varying(3) NOT NULL,
    limit_minor bigint NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS fx_rate_locks (
    lock_id text NOT NULL,
    source_currency character varying(3) NOT NULL,
    target_currency character varying(3) NOT NULL,
    base_rate text NOT NULL,
    effective_rate text NOT NULL,
    spread_bps bigint NOT NULL,
    rate_source text,
    amount_minor bigint NOT NULL,
    converted_minor bigint NOT NULL,
    spread_cost bigint DEFAULT 0 NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used_by character varying(64),
    used_at timestamp with time zone,
    created_at timestamp with time zone,
    corridor_id character varying(36) DEFAULT ''::character varying NOT NULL,
    pivot character varying(3) DEFAULT ''::character varying NOT NULL,
    official text
);

CREATE TABLE IF NOT EXISTS fx_rate_readings (
    pair character varying(7) NOT NULL,
    source character varying(64) NOT NULL,
    rate text NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    updated_by character varying(64) NOT NULL
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'corridor_fx_spreads_pkey' AND conrelid = 'corridor_fx_spreads'::regclass
    ) THEN
        ALTER TABLE corridor_fx_spreads ADD CONSTRAINT corridor_fx_spreads_pkey PRIMARY KEY (corridor_id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fx_position_limits_pkey' AND conrelid = 'fx_position_limits'::regclass
    ) THEN
        ALTER TABLE fx_position_limits ADD CONSTRAINT fx_position_limits_pkey PRIMARY KEY (environment, currency);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fx_rate_locks_pkey' AND conrelid = 'fx_rate_locks'::regclass
    ) THEN
        ALTER TABLE fx_rate_locks ADD CONSTRAINT fx_rate_locks_pkey PRIMARY KEY (lock_id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fx_rate_readings_pkey' AND conrelid = 'fx_rate_readings'::regclass
    ) THEN
        ALTER TABLE fx_rate_readings ADD CONSTRAINT fx_rate_readings_pkey PRIMARY KEY (pair, source);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_fx_rate_locks_expires_at ON fx_rate_locks USING btree (expires_at);

CREATE INDEX IF NOT EXISTS idx_fx_rate_locks_used_by ON fx_rate_locks USING btree (used_by);
