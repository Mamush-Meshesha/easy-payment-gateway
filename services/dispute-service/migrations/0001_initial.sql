-- dispute-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS disputes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    payment_id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    amount bigint NOT NULL,
    currency character varying(3) NOT NULL,
    reason character varying(50) NOT NULL,
    status character varying(50) NOT NULL,
    due_by timestamp with time zone NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    environment character varying(10) DEFAULT 'LIVE'::character varying NOT NULL,
    scheme character varying(50),
    hold_amount bigint DEFAULT 0 NOT NULL,
    hold_currency character varying(3),
    fx_rate character varying(40),
    money_state character varying(10) DEFAULT 'LEGACY'::character varying NOT NULL
);

CREATE TABLE IF NOT EXISTS evidences (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    dispute_id uuid NOT NULL,
    file_name character varying(255) NOT NULL,
    s3_key character varying(255) NOT NULL,
    mime_type character varying(100) NOT NULL,
    created_at timestamp with time zone
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'disputes_pkey' AND conrelid = 'disputes'::regclass
    ) THEN
        ALTER TABLE disputes ADD CONSTRAINT disputes_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'evidences_pkey' AND conrelid = 'evidences'::regclass
    ) THEN
        ALTER TABLE evidences ADD CONSTRAINT evidences_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_disputes_environment ON disputes USING btree (environment);

CREATE INDEX IF NOT EXISTS idx_disputes_merchant_id ON disputes USING btree (merchant_id);

CREATE INDEX IF NOT EXISTS idx_disputes_money_state ON disputes USING btree (money_state);

CREATE INDEX IF NOT EXISTS idx_disputes_payment_id ON disputes USING btree (payment_id);

CREATE INDEX IF NOT EXISTS idx_evidences_dispute_id ON evidences USING btree (dispute_id);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_evidences_dispute' AND conrelid = 'evidences'::regclass
    ) THEN
        ALTER TABLE evidences ADD CONSTRAINT fk_evidences_dispute FOREIGN KEY (dispute_id) REFERENCES disputes(id);
    END IF;
END $$;
