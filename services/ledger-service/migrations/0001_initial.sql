-- ledger-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS accounts (
    id uuid NOT NULL,
    owner_id uuid,
    environment character varying(10) DEFAULT 'LIVE'::character varying NOT NULL,
    name character varying(255) NOT NULL,
    type character varying(20) NOT NULL,
    account_group character varying(50),
    currency character varying(3) NOT NULL,
    balance bigint DEFAULT 0 NOT NULL,
    status character varying(20) DEFAULT 'ACTIVE'::character varying NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS journal_entries (
    id uuid NOT NULL,
    reference_type character varying(50) NOT NULL,
    reference_id character varying(255) NOT NULL,
    environment character varying(10) DEFAULT 'LIVE'::character varying NOT NULL,
    provider_id uuid,
    provider_transaction_id character varying(255),
    currency character varying(3) NOT NULL,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS journal_lines (
    id uuid NOT NULL,
    journal_entry_id uuid NOT NULL,
    account_id uuid NOT NULL,
    direction character varying(10) NOT NULL,
    amount bigint NOT NULL,
    created_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS outbox_events (
    event_id uuid NOT NULL,
    event_type character varying(100) NOT NULL,
    aggregate_type character varying(100) NOT NULL,
    aggregate_id character varying(255) NOT NULL,
    payload jsonb NOT NULL,
    status character varying(20) DEFAULT 'PENDING'::character varying NOT NULL,
    created_at timestamp with time zone,
    published_at timestamp with time zone
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'accounts_pkey' AND conrelid = 'accounts'::regclass
    ) THEN
        ALTER TABLE accounts ADD CONSTRAINT accounts_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'journal_entries_pkey' AND conrelid = 'journal_entries'::regclass
    ) THEN
        ALTER TABLE journal_entries ADD CONSTRAINT journal_entries_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'journal_lines_pkey' AND conrelid = 'journal_lines'::regclass
    ) THEN
        ALTER TABLE journal_lines ADD CONSTRAINT journal_lines_pkey PRIMARY KEY (id, created_at);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'outbox_events_pkey' AND conrelid = 'outbox_events'::regclass
    ) THEN
        ALTER TABLE outbox_events ADD CONSTRAINT outbox_events_pkey PRIMARY KEY (event_id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_accounts_account_group ON accounts USING btree (account_group);

CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_owner_group_currency_env ON accounts USING btree (owner_id, environment, account_group, currency);

CREATE INDEX IF NOT EXISTS idx_accounts_owner_id ON accounts USING btree (owner_id);

CREATE INDEX IF NOT EXISTS idx_journal_entries_provider_id ON journal_entries USING btree (provider_id);

CREATE INDEX IF NOT EXISTS idx_journal_entries_provider_transaction_id ON journal_entries USING btree (provider_transaction_id);

CREATE INDEX IF NOT EXISTS idx_journal_lines_account_id ON journal_lines USING btree (account_id);

CREATE UNIQUE INDEX IF NOT EXISTS idx_reference ON journal_entries USING btree (reference_type, reference_id);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_journal_entries_lines' AND conrelid = 'journal_lines'::regclass
    ) THEN
        ALTER TABLE journal_lines ADD CONSTRAINT fk_journal_entries_lines FOREIGN KEY (journal_entry_id) REFERENCES journal_entries(id);
    END IF;
END $$;
