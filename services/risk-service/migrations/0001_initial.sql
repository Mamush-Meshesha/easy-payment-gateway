-- risk-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS risk_decisions (
    id uuid NOT NULL,
    payment_id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    triggered_rule_id uuid,
    action_taken character varying(20) NOT NULL,
    reason text,
    ml_score real,
    amount bigint DEFAULT 0 NOT NULL,
    currency character varying(3) DEFAULT 'ETB'::character varying NOT NULL,
    requires3_ds boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone,
    environment character varying(4)
);

CREATE TABLE IF NOT EXISTS risk_rules (
    id uuid NOT NULL,
    name character varying(255) NOT NULL,
    priority bigint NOT NULL,
    condition jsonb NOT NULL,
    action character varying(20) NOT NULL,
    stop_processing boolean DEFAULT false NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    created_by character varying(64),
    updated_by character varying(64)
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'risk_decisions_pkey' AND conrelid = 'risk_decisions'::regclass
    ) THEN
        ALTER TABLE risk_decisions ADD CONSTRAINT risk_decisions_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'risk_rules_pkey' AND conrelid = 'risk_rules'::regclass
    ) THEN
        ALTER TABLE risk_rules ADD CONSTRAINT risk_rules_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_risk_decisions_environment ON risk_decisions USING btree (environment);

CREATE INDEX IF NOT EXISTS idx_risk_decisions_merchant_id ON risk_decisions USING btree (merchant_id);

CREATE INDEX IF NOT EXISTS idx_risk_decisions_payment_id ON risk_decisions USING btree (payment_id);

CREATE INDEX IF NOT EXISTS idx_risk_rules_priority ON risk_rules USING btree (priority);
