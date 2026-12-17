-- provider-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS provider_async_results (
    ref character varying(64) NOT NULL,
    provider character varying(50) NOT NULL,
    operation character varying(10) NOT NULL,
    external_ref character varying(100),
    status character varying(10) NOT NULL,
    receipt_ref character varying(100),
    result_code character varying(20),
    result_desc character varying(255),
    received_at timestamp with time zone NOT NULL,
    amount bigint DEFAULT 0 NOT NULL,
    fee bigint DEFAULT 0 NOT NULL,
    currency character varying(3) DEFAULT ''::character varying NOT NULL
);

CREATE TABLE IF NOT EXISTS provider_capabilities (
    id uuid NOT NULL,
    provider_id uuid NOT NULL,
    operation character varying(50) NOT NULL,
    currency character varying(3) NOT NULL,
    supports_refund boolean NOT NULL
);

CREATE TABLE IF NOT EXISTS providers (
    id uuid NOT NULL,
    code character varying(50) NOT NULL,
    name character varying(255) NOT NULL,
    country character varying(2),
    status character varying(20) NOT NULL,
    created_at timestamp with time zone,
    status_reason character varying(500),
    status_changed_at timestamp with time zone,
    status_changed_by character varying(64)
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'provider_async_results_pkey' AND conrelid = 'provider_async_results'::regclass
    ) THEN
        ALTER TABLE provider_async_results ADD CONSTRAINT provider_async_results_pkey PRIMARY KEY (ref);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'provider_capabilities_pkey' AND conrelid = 'provider_capabilities'::regclass
    ) THEN
        ALTER TABLE provider_capabilities ADD CONSTRAINT provider_capabilities_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'providers_pkey' AND conrelid = 'providers'::regclass
    ) THEN
        ALTER TABLE providers ADD CONSTRAINT providers_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_providers_code ON providers USING btree (code);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_providers_capabilities' AND conrelid = 'provider_capabilities'::regclass
    ) THEN
        ALTER TABLE provider_capabilities ADD CONSTRAINT fk_providers_capabilities FOREIGN KEY (provider_id) REFERENCES providers(id);
    END IF;
END $$;
