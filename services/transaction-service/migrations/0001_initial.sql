-- transaction-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS outbox_events (
    id uuid NOT NULL,
    event_type character varying(100) NOT NULL,
    payload jsonb NOT NULL,
    status character varying(20) DEFAULT 'PENDING'::character varying NOT NULL,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS transaction_status_histories (
    id uuid DEFAULT uuid_generate_v4() NOT NULL,
    transaction_id uuid NOT NULL,
    status character varying(20) NOT NULL,
    reason character varying(255),
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE IF NOT EXISTS transactions (
    id uuid DEFAULT uuid_generate_v4() NOT NULL,
    payment_id uuid NOT NULL,
    provider_id uuid NOT NULL,
    provider_transaction_id character varying(255) NOT NULL,
    amount bigint NOT NULL,
    currency character varying(3) NOT NULL,
    status character varying(20) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'outbox_events_pkey' AND conrelid = 'outbox_events'::regclass
    ) THEN
        ALTER TABLE outbox_events ADD CONSTRAINT outbox_events_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'transaction_status_histories_pkey' AND conrelid = 'transaction_status_histories'::regclass
    ) THEN
        ALTER TABLE transaction_status_histories ADD CONSTRAINT transaction_status_histories_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'transactions_pkey' AND conrelid = 'transactions'::regclass
    ) THEN
        ALTER TABLE transactions ADD CONSTRAINT transactions_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_transaction_transaction_status_histories_transaction_id ON transaction_status_histories USING btree (transaction_id);

CREATE INDEX IF NOT EXISTS idx_transaction_transactions_payment_id ON transactions USING btree (payment_id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_trans_provider_external ON transactions USING btree (provider_id, provider_transaction_id);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_transaction_transactions_status_history' AND conrelid = 'transaction_status_histories'::regclass
    ) THEN
        ALTER TABLE transaction_status_histories ADD CONSTRAINT fk_transaction_transactions_status_history FOREIGN KEY (transaction_id) REFERENCES transactions(id);
    END IF;
END $$;
