-- routing-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS corridor_usages (
    payment_id character varying(64) NOT NULL,
    corridor_id uuid NOT NULL,
    day character varying(10) NOT NULL,
    amount bigint NOT NULL,
    created_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS corridors (
    id uuid NOT NULL,
    src_country character varying(2) NOT NULL,
    dst_country character varying(2) NOT NULL,
    src_currency character varying(3) NOT NULL,
    dst_currency character varying(3) NOT NULL,
    collect_provider character varying(50) NOT NULL,
    payout_provider character varying(50) NOT NULL,
    enabled boolean NOT NULL,
    min_amount bigint DEFAULT 0 NOT NULL,
    max_amount bigint DEFAULT 0 NOT NULL,
    daily_limit bigint DEFAULT 0 NOT NULL,
    netting_enabled boolean DEFAULT false NOT NULL,
    updated_at timestamp with time zone,
    min_kyc_tier integer DEFAULT 1 NOT NULL,
    collect_timeout_min integer DEFAULT 1440 NOT NULL,
    payout_timeout_min integer DEFAULT 1440 NOT NULL,
    payout_retries integer DEFAULT 0 NOT NULL,
    return_after_min integer DEFAULT 4320 NOT NULL,
    fx_approval_ref character varying(100) DEFAULT ''::character varying NOT NULL,
    fx_approved_until character varying(10) DEFAULT ''::character varying NOT NULL
);

CREATE TABLE IF NOT EXISTS countries (
    iso2 character varying(2) NOT NULL,
    iso3 character varying(3) NOT NULL,
    name character varying(100) NOT NULL,
    phone_code character varying(4) NOT NULL,
    timezone character varying(64) NOT NULL,
    status character varying(20) NOT NULL,
    currencies text NOT NULL,
    languages text NOT NULL,
    regulator character varying(200) NOT NULL,
    papss_status character varying(20) NOT NULL,
    fx_regime character varying(20) NOT NULL,
    fx_notes text NOT NULL,
    repatriation_rules text NOT NULL,
    licence_route character varying(20) NOT NULL,
    licensee character varying(200) NOT NULL,
    data_residency character varying(20) NOT NULL,
    version bigint NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone,
    official_rate_source character varying(64) DEFAULT ''::character varying NOT NULL,
    business_days text DEFAULT '[]'::text NOT NULL,
    holidays text DEFAULT '[]'::text NOT NULL
);

CREATE TABLE IF NOT EXISTS country_changes (
    id uuid NOT NULL,
    iso2 character varying(2) NOT NULL,
    before text NOT NULL,
    after text NOT NULL,
    actor_id character varying(64) NOT NULL,
    reason text NOT NULL,
    changed_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS kpi_baselines (
    id uuid NOT NULL,
    corridor_id uuid NOT NULL,
    min_amount bigint NOT NULL,
    max_amount bigint NOT NULL,
    route_name character varying(200) NOT NULL,
    settlement_time_minutes bigint NOT NULL,
    total_cost_bps bigint NOT NULL,
    source character varying(200) NOT NULL,
    measured_on character varying(10) NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS merchant_corridors (
    merchant_id uuid NOT NULL,
    corridor_id uuid NOT NULL,
    enabled boolean NOT NULL,
    updated_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS rail_healths (
    rail character varying(50) NOT NULL,
    direction character varying(10) NOT NULL,
    environment character varying(10) NOT NULL,
    minute timestamp with time zone NOT NULL,
    calls bigint NOT NULL,
    failures bigint NOT NULL,
    latency_ms bigint NOT NULL
);

CREATE TABLE IF NOT EXISTS scheme_changes (
    id uuid NOT NULL,
    code character varying(50) NOT NULL,
    before text,
    after text NOT NULL,
    actor_id character varying(64) NOT NULL,
    reason text NOT NULL,
    changed_at timestamp with time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS schemes (
    code character varying(50) NOT NULL,
    currency character varying(3) NOT NULL,
    country character varying(2) NOT NULL,
    type character varying(20) NOT NULL,
    name character varying(100) NOT NULL,
    capabilities text NOT NULL,
    min_amount bigint NOT NULL,
    max_amount bigint NOT NULL,
    cut_off character varying(5) NOT NULL,
    enabled boolean NOT NULL,
    rails text NOT NULL,
    version bigint NOT NULL,
    updated_by character varying(64) NOT NULL,
    updated_at timestamp with time zone,
    dispute_response_days integer DEFAULT 7 NOT NULL
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'corridor_usages_pkey' AND conrelid = 'corridor_usages'::regclass
    ) THEN
        ALTER TABLE corridor_usages ADD CONSTRAINT corridor_usages_pkey PRIMARY KEY (payment_id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'corridors_pkey' AND conrelid = 'corridors'::regclass
    ) THEN
        ALTER TABLE corridors ADD CONSTRAINT corridors_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'countries_pkey' AND conrelid = 'countries'::regclass
    ) THEN
        ALTER TABLE countries ADD CONSTRAINT countries_pkey PRIMARY KEY (iso2);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'country_changes_pkey' AND conrelid = 'country_changes'::regclass
    ) THEN
        ALTER TABLE country_changes ADD CONSTRAINT country_changes_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'kpi_baselines_pkey' AND conrelid = 'kpi_baselines'::regclass
    ) THEN
        ALTER TABLE kpi_baselines ADD CONSTRAINT kpi_baselines_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'merchant_corridors_pkey' AND conrelid = 'merchant_corridors'::regclass
    ) THEN
        ALTER TABLE merchant_corridors ADD CONSTRAINT merchant_corridors_pkey PRIMARY KEY (merchant_id, corridor_id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'rail_healths_pkey' AND conrelid = 'rail_healths'::regclass
    ) THEN
        ALTER TABLE rail_healths ADD CONSTRAINT rail_healths_pkey PRIMARY KEY (rail, direction, environment, minute);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'scheme_changes_pkey' AND conrelid = 'scheme_changes'::regclass
    ) THEN
        ALTER TABLE scheme_changes ADD CONSTRAINT scheme_changes_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'schemes_pkey' AND conrelid = 'schemes'::regclass
    ) THEN
        ALTER TABLE schemes ADD CONSTRAINT schemes_pkey PRIMARY KEY (code, currency);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_baseline_key ON kpi_baselines USING btree (corridor_id, min_amount, max_amount, route_name);

CREATE UNIQUE INDEX IF NOT EXISTS idx_corridor_key ON corridors USING btree (src_country, dst_country, src_currency, dst_currency);

CREATE UNIQUE INDEX IF NOT EXISTS idx_countries_iso3 ON countries USING btree (iso3);

CREATE INDEX IF NOT EXISTS idx_country_changes_changed_at ON country_changes USING btree (changed_at);

CREATE INDEX IF NOT EXISTS idx_country_changes_iso2 ON country_changes USING btree (iso2);

CREATE INDEX IF NOT EXISTS idx_scheme_changes_changed_at ON scheme_changes USING btree (changed_at);

CREATE INDEX IF NOT EXISTS idx_scheme_changes_code ON scheme_changes USING btree (code);

CREATE INDEX IF NOT EXISTS idx_schemes_country ON schemes USING btree (country);

CREATE INDEX IF NOT EXISTS idx_usage_day ON corridor_usages USING btree (corridor_id, day);
