-- compliance-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS compliance_case_events (
    id bigint NOT NULL,
    case_id uuid NOT NULL,
    kind character varying(10) NOT NULL,
    actor_id character varying(64) NOT NULL,
    text text NOT NULL,
    at timestamp with time zone NOT NULL
);

CREATE SEQUENCE IF NOT EXISTS compliance_case_events_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE compliance_case_events_id_seq OWNED BY compliance_case_events.id;

CREATE TABLE IF NOT EXISTS compliance_cases (
    id uuid NOT NULL,
    environment character varying(10) NOT NULL,
    kind character varying(12) NOT NULL,
    subject character varying(10) NOT NULL,
    payment_id uuid,
    merchant_id character varying(64) NOT NULL,
    country character varying(2) NOT NULL,
    amount bigint NOT NULL,
    currency character varying(3) NOT NULL,
    held boolean NOT NULL,
    status character varying(10) NOT NULL,
    proposed character varying(10) NOT NULL,
    proposed_by character varying(64) NOT NULL,
    assignee_id character varying(64) NOT NULL,
    summary character varying(500) NOT NULL,
    sealed text NOT NULL,
    person_hash character varying(64) NOT NULL,
    applied_at timestamp with time zone,
    apply_error text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    closed_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS compliance_changes (
    id bigint NOT NULL,
    what character varying(80) NOT NULL,
    value text NOT NULL,
    actor_id character varying(64) NOT NULL,
    at timestamp with time zone NOT NULL
);

CREATE SEQUENCE IF NOT EXISTS compliance_changes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE compliance_changes_id_seq OWNED BY compliance_changes.id;

CREATE TABLE IF NOT EXISTS compliance_checks (
    payment_id uuid NOT NULL,
    environment character varying(10) NOT NULL,
    merchant_id character varying(64) NOT NULL,
    merchant_country character varying(2) NOT NULL,
    payer character varying(64) NOT NULL,
    beneficiary character varying(64) NOT NULL,
    payer_country character varying(2) NOT NULL,
    cross_border boolean NOT NULL,
    amount bigint NOT NULL,
    currency character varying(3) NOT NULL,
    merchant_amount bigint NOT NULL,
    merchant_currency character varying(3) NOT NULL,
    action character varying(10) NOT NULL,
    code character varying(40) NOT NULL,
    message character varying(300) NOT NULL,
    missing text NOT NULL,
    case_id uuid,
    screened boolean NOT NULL,
    lists text NOT NULL,
    score bigint NOT NULL,
    outcome character varying(30) NOT NULL,
    created_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS compliance_clearances (
    person_hash character varying(64) NOT NULL,
    list_code character varying(20) NOT NULL,
    entry_hash character varying(64) NOT NULL,
    case_id uuid NOT NULL,
    at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS compliance_country_rules (
    country character varying(2) NOT NULL,
    currency character varying(3) NOT NULL,
    travel_from bigint NOT NULL,
    large_from bigint NOT NULL,
    second_from bigint NOT NULL,
    retention_days bigint NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS compliance_list_entries (
    id bigint NOT NULL,
    list_code character varying(20) NOT NULL,
    ref character varying(200) NOT NULL,
    hash character varying(64) NOT NULL,
    data text NOT NULL,
    added_version bigint NOT NULL,
    removed_version bigint
);

CREATE SEQUENCE IF NOT EXISTS compliance_list_entries_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE compliance_list_entries_id_seq OWNED BY compliance_list_entries.id;

CREATE TABLE IF NOT EXISTS compliance_list_versions (
    list_code character varying(20) NOT NULL,
    version bigint NOT NULL,
    entries bigint NOT NULL,
    added bigint NOT NULL,
    removed bigint NOT NULL,
    actor_id character varying(64) NOT NULL,
    read_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS compliance_lists (
    code character varying(20) NOT NULL,
    name character varying(200) NOT NULL,
    kind character varying(12) NOT NULL,
    format character varying(20) NOT NULL,
    url character varying(500) NOT NULL,
    countries text NOT NULL,
    max_age_hours bigint NOT NULL,
    threshold bigint NOT NULL,
    enabled boolean NOT NULL,
    version bigint DEFAULT 0 NOT NULL,
    entries bigint DEFAULT 0 NOT NULL,
    checked_at timestamp with time zone,
    last_error text DEFAULT ''::text NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS compliance_merchant_checks (
    merchant_id character varying(64) NOT NULL,
    person_hash character varying(64) NOT NULL,
    lists text NOT NULL,
    at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS compliance_report_formats (
    country character varying(2) NOT NULL,
    kind character varying(12) NOT NULL,
    delimiter character varying(1) NOT NULL,
    date_format character varying(5) NOT NULL,
    columns text NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS compliance_rules (
    kind character varying(20) NOT NULL,
    name character varying(200) NOT NULL,
    count bigint NOT NULL,
    window_minutes bigint NOT NULL,
    within_percent bigint NOT NULL,
    round_to bigint NOT NULL,
    score bigint NOT NULL,
    enabled boolean NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS compliance_tier_limits (
    country character varying(2) NOT NULL,
    tier bigint NOT NULL,
    currency character varying(3) NOT NULL,
    per_payment bigint NOT NULL,
    per_month bigint NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS compliance_travel_records (
    payment_id uuid NOT NULL,
    environment character varying(10) NOT NULL,
    payer_country character varying(2) NOT NULL,
    sealed text NOT NULL,
    created_at timestamp with time zone NOT NULL
);

ALTER TABLE ONLY compliance_case_events ALTER COLUMN id SET DEFAULT nextval('compliance_case_events_id_seq'::regclass);

ALTER TABLE ONLY compliance_changes ALTER COLUMN id SET DEFAULT nextval('compliance_changes_id_seq'::regclass);

ALTER TABLE ONLY compliance_list_entries ALTER COLUMN id SET DEFAULT nextval('compliance_list_entries_id_seq'::regclass);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_case_events_pkey' AND conrelid = 'compliance_case_events'::regclass
    ) THEN
        ALTER TABLE compliance_case_events ADD CONSTRAINT compliance_case_events_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_cases_pkey' AND conrelid = 'compliance_cases'::regclass
    ) THEN
        ALTER TABLE compliance_cases ADD CONSTRAINT compliance_cases_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_changes_pkey' AND conrelid = 'compliance_changes'::regclass
    ) THEN
        ALTER TABLE compliance_changes ADD CONSTRAINT compliance_changes_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_checks_pkey' AND conrelid = 'compliance_checks'::regclass
    ) THEN
        ALTER TABLE compliance_checks ADD CONSTRAINT compliance_checks_pkey PRIMARY KEY (payment_id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_clearances_pkey' AND conrelid = 'compliance_clearances'::regclass
    ) THEN
        ALTER TABLE compliance_clearances ADD CONSTRAINT compliance_clearances_pkey PRIMARY KEY (person_hash, list_code, entry_hash);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_country_rules_pkey' AND conrelid = 'compliance_country_rules'::regclass
    ) THEN
        ALTER TABLE compliance_country_rules ADD CONSTRAINT compliance_country_rules_pkey PRIMARY KEY (country);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_list_entries_pkey' AND conrelid = 'compliance_list_entries'::regclass
    ) THEN
        ALTER TABLE compliance_list_entries ADD CONSTRAINT compliance_list_entries_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_list_versions_pkey' AND conrelid = 'compliance_list_versions'::regclass
    ) THEN
        ALTER TABLE compliance_list_versions ADD CONSTRAINT compliance_list_versions_pkey PRIMARY KEY (list_code, version);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_lists_pkey' AND conrelid = 'compliance_lists'::regclass
    ) THEN
        ALTER TABLE compliance_lists ADD CONSTRAINT compliance_lists_pkey PRIMARY KEY (code);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_merchant_checks_pkey' AND conrelid = 'compliance_merchant_checks'::regclass
    ) THEN
        ALTER TABLE compliance_merchant_checks ADD CONSTRAINT compliance_merchant_checks_pkey PRIMARY KEY (merchant_id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_report_formats_pkey' AND conrelid = 'compliance_report_formats'::regclass
    ) THEN
        ALTER TABLE compliance_report_formats ADD CONSTRAINT compliance_report_formats_pkey PRIMARY KEY (country, kind);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_rules_pkey' AND conrelid = 'compliance_rules'::regclass
    ) THEN
        ALTER TABLE compliance_rules ADD CONSTRAINT compliance_rules_pkey PRIMARY KEY (kind);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_tier_limits_pkey' AND conrelid = 'compliance_tier_limits'::regclass
    ) THEN
        ALTER TABLE compliance_tier_limits ADD CONSTRAINT compliance_tier_limits_pkey PRIMARY KEY (country, tier, currency);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'compliance_travel_records_pkey' AND conrelid = 'compliance_travel_records'::regclass
    ) THEN
        ALTER TABLE compliance_travel_records ADD CONSTRAINT compliance_travel_records_pkey PRIMARY KEY (payment_id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_compliance_case_events_case_id ON compliance_case_events USING btree (case_id);

CREATE INDEX IF NOT EXISTS idx_compliance_case_queue ON compliance_cases USING btree (environment, status, created_at);

CREATE INDEX IF NOT EXISTS idx_compliance_cases_applied_at ON compliance_cases USING btree (applied_at);

CREATE INDEX IF NOT EXISTS idx_compliance_cases_merchant_id ON compliance_cases USING btree (merchant_id);

CREATE UNIQUE INDEX IF NOT EXISTS idx_compliance_cases_payment_id ON compliance_cases USING btree (payment_id);

CREATE INDEX IF NOT EXISTS idx_compliance_cases_person_hash ON compliance_cases USING btree (person_hash);

CREATE INDEX IF NOT EXISTS idx_compliance_check_merchant ON compliance_checks USING btree (environment, merchant_id, created_at);

CREATE INDEX IF NOT EXISTS idx_compliance_check_payer ON compliance_checks USING btree (environment, payer, created_at);

CREATE INDEX IF NOT EXISTS idx_compliance_checks_beneficiary ON compliance_checks USING btree (beneficiary);

CREATE INDEX IF NOT EXISTS idx_compliance_checks_outcome ON compliance_checks USING btree (outcome);

CREATE INDEX IF NOT EXISTS idx_compliance_entry_list ON compliance_list_entries USING btree (list_code, removed_version);

CREATE INDEX IF NOT EXISTS idx_compliance_travel_records_created_at ON compliance_travel_records USING btree (created_at);
