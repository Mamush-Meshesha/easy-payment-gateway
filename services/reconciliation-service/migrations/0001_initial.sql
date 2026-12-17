-- reconciliation-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS recon_accounts (
    environment character varying(4) NOT NULL,
    partner character varying(50) NOT NULL,
    currency character varying(3) NOT NULL,
    format text DEFAULT ''::text NOT NULL,
    late_after_hours bigint DEFAULT 24 NOT NULL,
    pull boolean NOT NULL,
    starts_at timestamp with time zone,
    covered_to timestamp with time zone,
    opening bigint NOT NULL,
    net bigint NOT NULL,
    closing bigint,
    ledger bigint,
    problem character varying(300) DEFAULT ''::character varying NOT NULL,
    updated_by character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    opened boolean DEFAULT false NOT NULL
);

CREATE TABLE IF NOT EXISTS recon_break_events (
    id bigint NOT NULL,
    break_id uuid NOT NULL,
    kind character varying(10) NOT NULL,
    actor_id character varying(64) NOT NULL,
    text text NOT NULL,
    at timestamp with time zone
);

CREATE SEQUENCE IF NOT EXISTS recon_break_events_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE recon_break_events_id_seq OWNED BY recon_break_events.id;

CREATE TABLE IF NOT EXISTS recon_breaks (
    id uuid NOT NULL,
    environment character varying(4) NOT NULL,
    partner character varying(50) NOT NULL,
    currency character varying(3) NOT NULL,
    kind character varying(20) NOT NULL,
    status character varying(10) NOT NULL,
    movement_id character varying(100) NOT NULL,
    movement_kind character varying(20) NOT NULL,
    line_id uuid,
    statement_id uuid,
    payment_id character varying(36) NOT NULL,
    reference character varying(255) NOT NULL,
    "out" boolean NOT NULL,
    ours bigint NOT NULL,
    theirs bigint NOT NULL,
    summary character varying(500) NOT NULL,
    assignee_id character varying(64) NOT NULL,
    proposal character varying(10) NOT NULL,
    proposed_by character varying(64) NOT NULL,
    resolution character varying(10) NOT NULL,
    resolved_by character varying(64) NOT NULL,
    occurred_at timestamp with time zone,
    created_at timestamp with time zone,
    closed_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS recon_cursors (
    source character varying(20) NOT NULL,
    environment character varying(4) NOT NULL,
    after character varying(40) NOT NULL,
    after_id character varying(100) NOT NULL
);

CREATE TABLE IF NOT EXISTS recon_entries (
    id character varying(100) NOT NULL,
    environment character varying(4) NOT NULL,
    partner character varying(50) NOT NULL,
    currency character varying(3) NOT NULL,
    amount bigint NOT NULL,
    debit character varying(30) NOT NULL,
    credit character varying(30) NOT NULL,
    posted boolean NOT NULL,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS recon_lines (
    id uuid NOT NULL,
    statement_id uuid NOT NULL,
    "references" text NOT NULL,
    "out" boolean NOT NULL,
    amount bigint NOT NULL,
    fee bigint NOT NULL,
    has_fee boolean NOT NULL,
    at timestamp with time zone,
    text character varying(500) NOT NULL,
    movement_id character varying(100) NOT NULL
);

CREATE TABLE IF NOT EXISTS recon_movements (
    id character varying(100) NOT NULL,
    environment character varying(4) NOT NULL,
    partner character varying(50) NOT NULL,
    currency character varying(3) NOT NULL,
    kind character varying(20) NOT NULL,
    payment_id character varying(36) NOT NULL,
    corridor_id character varying(36) NOT NULL,
    "out" boolean NOT NULL,
    amount bigint NOT NULL,
    failed boolean NOT NULL,
    at timestamp with time zone,
    state character varying(10) NOT NULL,
    line_id uuid,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS recon_payments (
    id character varying(36) NOT NULL,
    environment character varying(4) NOT NULL,
    corridor_id character varying(36) NOT NULL,
    collected_at timestamp with time zone,
    reconciled_at timestamp with time zone,
    broken boolean NOT NULL,
    had_break boolean NOT NULL,
    told boolean NOT NULL
);

CREATE TABLE IF NOT EXISTS recon_references (
    environment character varying(4) NOT NULL,
    partner character varying(50) NOT NULL,
    reference character varying(255) NOT NULL,
    movement_id character varying(100) NOT NULL
);

CREATE TABLE IF NOT EXISTS recon_statements (
    id uuid NOT NULL,
    environment character varying(4) NOT NULL,
    partner character varying(50) NOT NULL,
    currency character varying(3) NOT NULL,
    source character varying(4) NOT NULL,
    file_name character varying(255) NOT NULL,
    starts_at timestamp with time zone NOT NULL,
    ends_at timestamp with time zone NOT NULL,
    closing bigint,
    net bigint NOT NULL,
    difference bigint NOT NULL,
    lines bigint NOT NULL,
    matched bigint NOT NULL,
    actor_id character varying(64) NOT NULL,
    created_at timestamp with time zone
);

ALTER TABLE ONLY recon_break_events ALTER COLUMN id SET DEFAULT nextval('recon_break_events_id_seq'::regclass);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_accounts_pkey' AND conrelid = 'recon_accounts'::regclass
    ) THEN
        ALTER TABLE recon_accounts ADD CONSTRAINT recon_accounts_pkey PRIMARY KEY (environment, partner, currency);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_break_events_pkey' AND conrelid = 'recon_break_events'::regclass
    ) THEN
        ALTER TABLE recon_break_events ADD CONSTRAINT recon_break_events_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_breaks_pkey' AND conrelid = 'recon_breaks'::regclass
    ) THEN
        ALTER TABLE recon_breaks ADD CONSTRAINT recon_breaks_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_cursors_pkey' AND conrelid = 'recon_cursors'::regclass
    ) THEN
        ALTER TABLE recon_cursors ADD CONSTRAINT recon_cursors_pkey PRIMARY KEY (source, environment);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_entries_pkey' AND conrelid = 'recon_entries'::regclass
    ) THEN
        ALTER TABLE recon_entries ADD CONSTRAINT recon_entries_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_lines_pkey' AND conrelid = 'recon_lines'::regclass
    ) THEN
        ALTER TABLE recon_lines ADD CONSTRAINT recon_lines_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_movements_pkey' AND conrelid = 'recon_movements'::regclass
    ) THEN
        ALTER TABLE recon_movements ADD CONSTRAINT recon_movements_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_payments_pkey' AND conrelid = 'recon_payments'::regclass
    ) THEN
        ALTER TABLE recon_payments ADD CONSTRAINT recon_payments_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_references_pkey' AND conrelid = 'recon_references'::regclass
    ) THEN
        ALTER TABLE recon_references ADD CONSTRAINT recon_references_pkey PRIMARY KEY (environment, partner, reference);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'recon_statements_pkey' AND conrelid = 'recon_statements'::regclass
    ) THEN
        ALTER TABLE recon_statements ADD CONSTRAINT recon_statements_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_recon_break_events_break_id ON recon_break_events USING btree (break_id);

CREATE INDEX IF NOT EXISTS idx_recon_break_queue ON recon_breaks USING btree (environment, status);

CREATE INDEX IF NOT EXISTS idx_recon_breaks_line_id ON recon_breaks USING btree (line_id);

CREATE INDEX IF NOT EXISTS idx_recon_breaks_movement_id ON recon_breaks USING btree (movement_id);

CREATE INDEX IF NOT EXISTS idx_recon_breaks_payment_id ON recon_breaks USING btree (payment_id);

CREATE INDEX IF NOT EXISTS idx_recon_breaks_statement_id ON recon_breaks USING btree (statement_id);

CREATE INDEX IF NOT EXISTS idx_recon_entries_posted ON recon_entries USING btree (posted);

CREATE INDEX IF NOT EXISTS idx_recon_lines_movement_id ON recon_lines USING btree (movement_id);

CREATE INDEX IF NOT EXISTS idx_recon_lines_statement_id ON recon_lines USING btree (statement_id);

CREATE INDEX IF NOT EXISTS idx_recon_movement_account ON recon_movements USING btree (environment, partner, currency, state);

CREATE INDEX IF NOT EXISTS idx_recon_movements_payment_id ON recon_movements USING btree (payment_id);

CREATE INDEX IF NOT EXISTS idx_recon_payment_day ON recon_payments USING btree (environment, collected_at);

CREATE INDEX IF NOT EXISTS idx_recon_payments_told ON recon_payments USING btree (told);

CREATE INDEX IF NOT EXISTS idx_recon_statement_account ON recon_statements USING btree (environment, partner, currency, ends_at);
