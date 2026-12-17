-- billing-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS invoices (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    subscription_id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    customer_id character varying(255) NOT NULL,
    amount bigint NOT NULL,
    tax_amount bigint DEFAULT 0,
    currency character varying(3) NOT NULL,
    status character varying(50) NOT NULL,
    payment_id uuid,
    attempt_count bigint DEFAULT 0,
    due_date timestamp with time zone NOT NULL,
    next_retry_at timestamp with time zone,
    paid_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS plans (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    merchant_id uuid NOT NULL,
    name character varying(255) NOT NULL,
    description text,
    amount bigint NOT NULL,
    currency character varying(3) NOT NULL,
    "interval" character varying(50) NOT NULL,
    interval_count bigint DEFAULT 1,
    trial_period_days bigint DEFAULT 0,
    is_active boolean DEFAULT true,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS subscriptions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    plan_id uuid NOT NULL,
    customer_id character varying(255) NOT NULL,
    merchant_id uuid NOT NULL,
    default_payment_method_id uuid,
    status character varying(50) NOT NULL,
    current_period_start timestamp with time zone NOT NULL,
    current_period_end timestamp with time zone NOT NULL,
    trial_ends_at timestamp with time zone,
    next_billing_at timestamp with time zone,
    cancel_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'invoices_pkey' AND conrelid = 'invoices'::regclass
    ) THEN
        ALTER TABLE invoices ADD CONSTRAINT invoices_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'plans_pkey' AND conrelid = 'plans'::regclass
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'subscriptions_pkey' AND conrelid = 'subscriptions'::regclass
    ) THEN
        ALTER TABLE subscriptions ADD CONSTRAINT subscriptions_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_invoices_merchant_id ON invoices USING btree (merchant_id);

CREATE INDEX IF NOT EXISTS idx_invoices_subscription_id ON invoices USING btree (subscription_id);

CREATE INDEX IF NOT EXISTS idx_plans_merchant_id ON plans USING btree (merchant_id);

CREATE INDEX IF NOT EXISTS idx_subscriptions_customer_id ON subscriptions USING btree (customer_id);

CREATE INDEX IF NOT EXISTS idx_subscriptions_merchant_id ON subscriptions USING btree (merchant_id);

CREATE INDEX IF NOT EXISTS idx_subscriptions_plan_id ON subscriptions USING btree (plan_id);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_invoices_subscription' AND conrelid = 'invoices'::regclass
    ) THEN
        ALTER TABLE invoices ADD CONSTRAINT fk_invoices_subscription FOREIGN KEY (subscription_id) REFERENCES subscriptions(id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_subscriptions_plan' AND conrelid = 'subscriptions'::regclass
    ) THEN
        ALTER TABLE subscriptions ADD CONSTRAINT fk_subscriptions_plan FOREIGN KEY (plan_id) REFERENCES plans(id);
    END IF;
END $$;
