-- pricing-service: initial reviewed PostgreSQL schema migration.
-- Generated from authoritative GORM models; never drops existing data.

CREATE TABLE IF NOT EXISTS price_changes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    price_id uuid NOT NULL,
    currency character varying(3) NOT NULL,
    action character varying(10) NOT NULL,
    before jsonb,
    after jsonb,
    actor_id character varying(64) NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE IF NOT EXISTS prices (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    merchant_id character varying(36) DEFAULT ''::character varying NOT NULL,
    currency character varying(3) NOT NULL,
    payment_method character varying(50) DEFAULT ''::character varying NOT NULL,
    min_volume bigint DEFAULT 0 NOT NULL,
    rate_bps bigint NOT NULL,
    fixed_fee bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by character varying(64) DEFAULT ''::character varying NOT NULL,
    corridor_id character varying(36) DEFAULT ''::character varying NOT NULL,
    min_fee bigint DEFAULT 0 NOT NULL,
    max_fee bigint DEFAULT 0 NOT NULL,
    allow_below_cost boolean DEFAULT false NOT NULL,
    CONSTRAINT chk_prices_fixed_fee CHECK ((fixed_fee >= 0)),
    CONSTRAINT chk_prices_max_fee CHECK ((max_fee >= 0)),
    CONSTRAINT chk_prices_min_fee CHECK ((min_fee >= 0)),
    CONSTRAINT chk_prices_rate_bps CHECK (((rate_bps >= 0) AND (rate_bps <= 10000)))
);

CREATE TABLE IF NOT EXISTS pricing_settings (
    id bigint NOT NULL,
    kind character varying(10) NOT NULL,
    key character varying(120) NOT NULL,
    value jsonb NOT NULL,
    removed boolean NOT NULL,
    actor_id character varying(64) NOT NULL,
    reason text NOT NULL,
    changed_at timestamp with time zone NOT NULL
);

CREATE SEQUENCE IF NOT EXISTS pricing_settings_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE pricing_settings_id_seq OWNED BY pricing_settings.id;

ALTER TABLE ONLY pricing_settings ALTER COLUMN id SET DEFAULT nextval('pricing_settings_id_seq'::regclass);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'price_changes_pkey' AND conrelid = 'price_changes'::regclass
    ) THEN
        ALTER TABLE price_changes ADD CONSTRAINT price_changes_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'prices_pkey' AND conrelid = 'prices'::regclass
    ) THEN
        ALTER TABLE prices ADD CONSTRAINT prices_pkey PRIMARY KEY (id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'pricing_settings_pkey' AND conrelid = 'pricing_settings'::regclass
    ) THEN
        ALTER TABLE pricing_settings ADD CONSTRAINT pricing_settings_pkey PRIMARY KEY (id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_price_changes_changed_at ON price_changes USING btree (changed_at);

CREATE INDEX IF NOT EXISTS idx_price_changes_currency ON price_changes USING btree (currency);

CREATE INDEX IF NOT EXISTS idx_price_changes_price_id ON price_changes USING btree (price_id);

CREATE UNIQUE INDEX IF NOT EXISTS idx_price_key ON prices USING btree (merchant_id, corridor_id, currency, payment_method, min_volume);

CREATE INDEX IF NOT EXISTS idx_setting_key ON pricing_settings USING btree (kind, key);

DROP INDEX IF EXISTS idx_price_scope;
