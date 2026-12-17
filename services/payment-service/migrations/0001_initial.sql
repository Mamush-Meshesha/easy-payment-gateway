-- payment-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS checkout_sessions (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    idempotency_key character varying(255) NOT NULL,
    environment character varying(10) NOT NULL,
    amount bigint NOT NULL,
    currency character varying(3) NOT NULL,
    merchant_reference character varying(255) NOT NULL,
    customer_id character varying(255) NOT NULL,
    return_url character varying(1024) NOT NULL,
    cancel_url character varying(1024) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS fee_invoices (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    environment character varying(10) NOT NULL,
    period character varying(7) NOT NULL,
    year bigint NOT NULL,
    sequence bigint NOT NULL,
    seller text NOT NULL,
    buyer text NOT NULL,
    lines text NOT NULL,
    issued_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    id uuid NOT NULL,
    merchant_id uuid,
    idempotency_key character varying(255),
    payment_id uuid,
    status character varying(20),
    payload_hash character varying(255),
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS payment_legs (
    id uuid NOT NULL,
    payment_id uuid NOT NULL,
    leg character varying(20) NOT NULL,
    status character varying(20) NOT NULL,
    provider_code character varying(50),
    external_ref character varying(255),
    amount bigint,
    currency character varying(3),
    cost_amount bigint,
    cost_currency character varying(3),
    started_at timestamp with time zone,
    completed_at timestamp with time zone,
    expected_at timestamp with time zone,
    cost_source character varying(10) DEFAULT ''::character varying NOT NULL
);

CREATE TABLE IF NOT EXISTS payment_outbox_events (
    id uuid NOT NULL,
    aggregate_type character varying(100) NOT NULL,
    aggregate_id character varying(255) NOT NULL,
    event_type character varying(100) NOT NULL,
    payload jsonb NOT NULL,
    status character varying(20) DEFAULT 'PENDING'::character varying NOT NULL,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS payment_quotes (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    environment character varying(10) NOT NULL,
    payer_amount bigint NOT NULL,
    payer_currency character varying(3) NOT NULL,
    payer_country character varying(2) NOT NULL,
    payment_method character varying(100) NOT NULL,
    merchant_amount bigint NOT NULL,
    merchant_currency character varying(3) NOT NULL,
    fee_amount bigint NOT NULL,
    corridor_id character varying(36) NOT NULL,
    fx_rate character varying(40) NOT NULL,
    fx_margin bigint NOT NULL,
    fx_lock_id character varying(64) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    payment_id uuid,
    created_at timestamp with time zone,
    expired_event_at timestamp with time zone,
    fx_pivot character varying(3) DEFAULT ''::character varying NOT NULL,
    official_rates text,
    tax_amount bigint DEFAULT 0 NOT NULL,
    tax_country character varying(2) DEFAULT ''::character varying NOT NULL,
    expected_costs text,
    margin bigint,
    payer_details text,
    checkout_session_id uuid,
    scheme character varying(50) DEFAULT ''::character varying NOT NULL
);

CREATE TABLE IF NOT EXISTS payment_state_histories (
    id uuid NOT NULL,
    payment_id uuid,
    from_status character varying(30),
    to_status character varying(30) NOT NULL,
    reason character varying(255),
    created_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS payments (
    id uuid NOT NULL,
    merchant_id uuid,
    environment character varying(10) DEFAULT 'LIVE'::character varying NOT NULL,
    merchant_reference character varying(255),
    amount bigint NOT NULL,
    refunded_amount bigint DEFAULT 0 NOT NULL,
    currency character varying(3) NOT NULL,
    status character varying(30) NOT NULL,
    provider_id uuid,
    customer_id character varying(255),
    ip_address character varying(45),
    payment_method character varying(100),
    return_url character varying(1024),
    cancel_url character varying(1024),
    provider_tx_id character varying(255),
    provider_ref character varying(255),
    payer_msisdn character varying(255),
    payer_country character varying(2),
    is_cross_border boolean DEFAULT false NOT NULL,
    corridor_id character varying(36),
    settlement_currency character varying(3),
    settlement_amount bigint,
    fx_lock_id character varying(64),
    fx_rate character varying(40),
    fee_amount bigint,
    settlement_status character varying(20),
    version bigint DEFAULT 1 NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    priced_at timestamp with time zone,
    quote_id uuid,
    collect_until timestamp with time zone,
    payout_timeout_min integer DEFAULT 0 NOT NULL,
    payout_retries integer DEFAULT 0 NOT NULL,
    return_after_min integer DEFAULT 0 NOT NULL,
    payout_attempt integer DEFAULT 0 NOT NULL,
    retry_at timestamp with time zone,
    return_at timestamp with time zone,
    return_attempt integer DEFAULT 0 NOT NULL,
    return_fx_result bigint,
    payout_held boolean DEFAULT false NOT NULL,
    tax_amount bigint DEFAULT 0 NOT NULL,
    tax_country character varying(2) DEFAULT ''::character varying NOT NULL,
    expected_costs text,
    margin bigint,
    revenue_shared_at timestamp with time zone,
    checkout_url character varying(2048),
    reconciled_at timestamp with time zone,
    scheme character varying(50) DEFAULT ''::character varying NOT NULL,
    checkout_session_id uuid
);

CREATE TABLE IF NOT EXISTS refund_state_histories (
    id uuid NOT NULL,
    refund_id uuid,
    from_status character varying(30),
    to_status character varying(30) NOT NULL,
    reason character varying(255),
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS refunds (
    id uuid NOT NULL,
    payment_id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    environment character varying(10) DEFAULT 'LIVE'::character varying NOT NULL,
    amount bigint NOT NULL,
    currency character varying(3) NOT NULL,
    status character varying(30) NOT NULL,
    reason character varying(255),
    idempotency_key character varying(255) NOT NULL,
    provider_refund_id character varying(255),
    version bigint DEFAULT 1 NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    merchant_amount bigint DEFAULT 0 NOT NULL,
    merchant_currency character varying(3),
    fx_rate character varying(40)
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'checkout_sessions_pkey' AND conrelid = 'checkout_sessions'::regclass
    ) THEN
        ALTER TABLE checkout_sessions ADD CONSTRAINT checkout_sessions_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fee_invoices_pkey' AND conrelid = 'fee_invoices'::regclass
    ) THEN
        ALTER TABLE fee_invoices ADD CONSTRAINT fee_invoices_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'idempotency_keys_pkey' AND conrelid = 'idempotency_keys'::regclass
    ) THEN
        ALTER TABLE idempotency_keys ADD CONSTRAINT idempotency_keys_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'payment_legs_pkey' AND conrelid = 'payment_legs'::regclass
    ) THEN
        ALTER TABLE payment_legs ADD CONSTRAINT payment_legs_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'payment_outbox_events_pkey' AND conrelid = 'payment_outbox_events'::regclass
    ) THEN
        ALTER TABLE payment_outbox_events ADD CONSTRAINT payment_outbox_events_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'payment_quotes_pkey' AND conrelid = 'payment_quotes'::regclass
    ) THEN
        ALTER TABLE payment_quotes ADD CONSTRAINT payment_quotes_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'payment_state_histories_pkey' AND conrelid = 'payment_state_histories'::regclass
    ) THEN
        ALTER TABLE payment_state_histories ADD CONSTRAINT payment_state_histories_pkey PRIMARY KEY (id, created_at);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'payments_pkey' AND conrelid = 'payments'::regclass
    ) THEN
        ALTER TABLE payments ADD CONSTRAINT payments_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'refund_state_histories_pkey' AND conrelid = 'refund_state_histories'::regclass
    ) THEN
        ALTER TABLE refund_state_histories ADD CONSTRAINT refund_state_histories_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'refunds_pkey' AND conrelid = 'refunds'::regclass
    ) THEN
        ALTER TABLE refunds ADD CONSTRAINT refunds_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_checkout_key ON checkout_sessions USING btree (merchant_id, idempotency_key);

CREATE UNIQUE INDEX IF NOT EXISTS idx_fee_invoice_number ON fee_invoices USING btree (environment, year, sequence);

CREATE UNIQUE INDEX IF NOT EXISTS idx_fee_invoice_period ON fee_invoices USING btree (merchant_id, environment, period);

CREATE UNIQUE INDEX IF NOT EXISTS idx_merchant_idem ON idempotency_keys USING btree (merchant_id, idempotency_key);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_leg ON payment_legs USING btree (payment_id, leg);

CREATE INDEX IF NOT EXISTS idx_payment_legs_external_ref ON payment_legs USING btree (external_ref);

CREATE INDEX IF NOT EXISTS idx_payment_legs_open ON payment_legs USING btree (started_at) WHERE ((status)::text = 'PENDING'::text);

CREATE INDEX IF NOT EXISTS idx_payment_outbox_waiting ON payment_outbox_events USING btree (created_at) WHERE ((status)::text = 'PENDING'::text);

CREATE INDEX IF NOT EXISTS idx_payment_quotes_expires_at ON payment_quotes USING btree (expires_at);

CREATE INDEX IF NOT EXISTS idx_payment_quotes_merchant_id ON payment_quotes USING btree (merchant_id);

CREATE INDEX IF NOT EXISTS idx_payment_state_histories_payment_id ON payment_state_histories USING btree (payment_id);

CREATE INDEX IF NOT EXISTS idx_payments_checkout_session_id ON payments USING btree (checkout_session_id);

CREATE INDEX IF NOT EXISTS idx_payments_merchant_env_created ON payments USING btree (merchant_id, environment, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_payments_merchant_id ON payments USING btree (merchant_id);

CREATE INDEX IF NOT EXISTS idx_payments_merchant_reference ON payments USING btree (merchant_reference);

CREATE INDEX IF NOT EXISTS idx_payments_provider_id ON payments USING btree (provider_id);

CREATE INDEX IF NOT EXISTS idx_payments_provider_tx_id ON payments USING btree (provider_tx_id);

CREATE INDEX IF NOT EXISTS idx_payments_return_at ON payments USING btree (return_at);

CREATE INDEX IF NOT EXISTS idx_payments_return_failed ON payments USING btree (settlement_status) WHERE ((settlement_status)::text = 'RETURN_FAILED'::text);

CREATE INDEX IF NOT EXISTS idx_payments_status ON payments USING btree (status);

CREATE INDEX IF NOT EXISTS idx_payments_updated_at ON payments USING btree (updated_at);

CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_idem ON refunds USING btree (idempotency_key);

CREATE INDEX IF NOT EXISTS idx_refund_state_histories_refund_id ON refund_state_histories USING btree (refund_id);

CREATE INDEX IF NOT EXISTS idx_refunds_merchant_id ON refunds USING btree (merchant_id);

CREATE INDEX IF NOT EXISTS idx_refunds_payment_id ON refunds USING btree (payment_id);

CREATE TABLE IF NOT EXISTS payment_links (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    slug character varying(64) NOT NULL,
    title character varying(255) NOT NULL,
    description text,
    amount bigint DEFAULT 0 NOT NULL,
    currency character varying(3) DEFAULT 'ETB'::character varying NOT NULL,
    link_type character varying(20) DEFAULT 'MULTI_USE'::character varying NOT NULL,
    status character varying(20) DEFAULT 'ACTIVE'::character varying NOT NULL,
    expires_at timestamp with time zone,
    redirect_url text,
    qr_code_data text,
    metadata text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT payment_links_pkey PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS idx_payment_links_merchant_id ON payment_links USING btree (merchant_id);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_links_slug ON payment_links USING btree (slug);
