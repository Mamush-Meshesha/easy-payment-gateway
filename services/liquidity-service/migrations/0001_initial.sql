-- liquidity-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS liquidity_bank_accounts (
    environment character varying(4) NOT NULL,
    country character varying(2) NOT NULL,
    currency character varying(3) NOT NULL,
    name character varying(140) NOT NULL,
    bic character varying(11) NOT NULL,
    account character varying(34) NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone,
    opens_at character varying(5) DEFAULT ''::character varying NOT NULL,
    cut_off character varying(5) DEFAULT ''::character varying NOT NULL
);

CREATE TABLE IF NOT EXISTS liquidity_instructions (
    id uuid NOT NULL,
    environment character varying(4) NOT NULL,
    from_country character varying(2) NOT NULL,
    from_currency character varying(3) NOT NULL,
    from_amount bigint NOT NULL,
    to_country character varying(2) NOT NULL,
    to_currency character varying(3) NOT NULL,
    to_amount bigint NOT NULL,
    route character varying(10) NOT NULL,
    status character varying(10) NOT NULL,
    payments bigint NOT NULL,
    reference character varying(200) NOT NULL,
    sold_amount bigint NOT NULL,
    bought_amount bigint NOT NULL,
    resolved_by character varying(64) NOT NULL,
    resolved_at timestamp with time zone,
    created_at timestamp with time zone,
    message_id character varying(35) DEFAULT ''::character varying NOT NULL,
    sent_at timestamp with time zone,
    bank_status character varying(10) DEFAULT ''::character varying NOT NULL,
    bank_reason character varying(500) DEFAULT ''::character varying NOT NULL,
    send_problem character varying(500) DEFAULT ''::character varying NOT NULL,
    settle_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS liquidity_messages (
    id uuid NOT NULL,
    environment character varying(4) NOT NULL,
    route character varying(10) NOT NULL,
    direction character varying(3) NOT NULL,
    name character varying(200) NOT NULL,
    kind character varying(20) NOT NULL,
    instruction_id uuid,
    payload text NOT NULL,
    note character varying(500) NOT NULL,
    done_at timestamp with time zone,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS liquidity_payments (
    id uuid NOT NULL,
    environment character varying(4) NOT NULL,
    src_country character varying(2) NOT NULL,
    src_currency character varying(3) NOT NULL,
    src_amount bigint NOT NULL,
    dst_country character varying(2) NOT NULL,
    dst_currency character varying(3) NOT NULL,
    dst_amount bigint NOT NULL,
    partner character varying(50) NOT NULL,
    netting boolean NOT NULL,
    pool_id uuid,
    covered_at timestamp with time zone,
    settled_at timestamp with time zone,
    ended_at timestamp with time zone,
    returned boolean NOT NULL,
    instruction_id uuid,
    netted_at timestamp with time zone,
    back_instruction_id uuid,
    back_netted_at timestamp with time zone,
    created_at timestamp with time zone,
    expected_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS liquidity_pools (
    id uuid NOT NULL,
    environment character varying(4) NOT NULL,
    country character varying(2) NOT NULL,
    currency character varying(3) NOT NULL,
    partner character varying(50) NOT NULL,
    min_balance bigint NOT NULL,
    target_balance bigint NOT NULL,
    max_balance bigint NOT NULL,
    enabled boolean NOT NULL,
    balance bigint NOT NULL,
    balance_at timestamp with time zone,
    reports_balance boolean NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'liquidity_bank_accounts_pkey' AND conrelid = 'liquidity_bank_accounts'::regclass
    ) THEN
        ALTER TABLE liquidity_bank_accounts ADD CONSTRAINT liquidity_bank_accounts_pkey PRIMARY KEY (environment, country, currency);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'liquidity_instructions_pkey' AND conrelid = 'liquidity_instructions'::regclass
    ) THEN
        ALTER TABLE liquidity_instructions ADD CONSTRAINT liquidity_instructions_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'liquidity_messages_pkey' AND conrelid = 'liquidity_messages'::regclass
    ) THEN
        ALTER TABLE liquidity_messages ADD CONSTRAINT liquidity_messages_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'liquidity_payments_pkey' AND conrelid = 'liquidity_payments'::regclass
    ) THEN
        ALTER TABLE liquidity_payments ADD CONSTRAINT liquidity_payments_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'liquidity_pools_pkey' AND conrelid = 'liquidity_pools'::regclass
    ) THEN
        ALTER TABLE liquidity_pools ADD CONSTRAINT liquidity_pools_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_liquidity_instructions_message_id ON liquidity_instructions USING btree (message_id);

CREATE INDEX IF NOT EXISTS idx_liquidity_messages_done_at ON liquidity_messages USING btree (done_at);

CREATE INDEX IF NOT EXISTS idx_liquidity_messages_instruction_id ON liquidity_messages USING btree (instruction_id);

CREATE INDEX IF NOT EXISTS idx_liquidity_payments_back_instruction_id ON liquidity_payments USING btree (back_instruction_id);

CREATE INDEX IF NOT EXISTS idx_liquidity_payments_instruction_id ON liquidity_payments USING btree (instruction_id);

CREATE INDEX IF NOT EXISTS idx_liquidity_payments_netted_at ON liquidity_payments USING btree (netted_at);

CREATE INDEX IF NOT EXISTS idx_liquidity_payments_pool_id ON liquidity_payments USING btree (pool_id);

CREATE INDEX IF NOT EXISTS idx_lq_instr ON liquidity_instructions USING btree (environment, status);

CREATE UNIQUE INDEX IF NOT EXISTS idx_lq_message ON liquidity_messages USING btree (environment, route, direction, name);

CREATE INDEX IF NOT EXISTS idx_lq_open ON liquidity_payments USING btree (environment, settled_at);

CREATE INDEX IF NOT EXISTS idx_pool_place ON liquidity_pools USING btree (environment, country, currency);
