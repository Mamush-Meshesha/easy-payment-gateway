-- settlement-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS payouts (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    currency character varying(3) NOT NULL,
    amount bigint NOT NULL,
    status character varying(30) NOT NULL,
    idempotency_key character varying(100) NOT NULL,
    ledger_reservation_ref character varying(100),
    provider_reference character varying(100),
    destination_token character varying(255),
    destination_bank character varying(100),
    destination_method character varying(20),
    destination_country character varying(2),
    provider_code character varying(50),
    environment character varying(10),
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    destination_name character varying(255),
    rail character varying(50),
    payment_id uuid,
    fee bigint DEFAULT 0 NOT NULL,
    reported_state character varying(30) DEFAULT ''::character varying NOT NULL,
    payment_attempt integer DEFAULT 0 NOT NULL,
    resolve_until timestamp with time zone
);

CREATE TABLE IF NOT EXISTS tax_rates (
    country character varying(2) NOT NULL,
    effective_from date NOT NULL,
    rate_bps bigint NOT NULL,
    CONSTRAINT chk_tax_rates_rate_bps CHECK (((rate_bps >= 0) AND (rate_bps <= 10000)))
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'payouts_pkey' AND conrelid = 'payouts'::regclass
    ) THEN
        ALTER TABLE payouts ADD CONSTRAINT payouts_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'tax_rates_pkey' AND conrelid = 'tax_rates'::regclass
    ) THEN
        ALTER TABLE tax_rates ADD CONSTRAINT tax_rates_pkey PRIMARY KEY (country, effective_from);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_merchant_idemp ON payouts USING btree (merchant_id, idempotency_key);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payout_payment_attempt ON payouts USING btree (payment_id, payment_attempt);

CREATE INDEX IF NOT EXISTS idx_payouts_updated_at ON payouts USING btree (updated_at);
