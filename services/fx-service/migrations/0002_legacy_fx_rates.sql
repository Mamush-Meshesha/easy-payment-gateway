-- fx-service: copy legacy fx_rates rows into fx_rate_readings when upgrading an
-- older database. Does not drop fx_rates (versioned migrations never drop data
-- automatically).
DO $$
BEGIN
    IF to_regclass('public.fx_rates') IS NOT NULL THEN
        INSERT INTO fx_rate_readings (pair, source, rate, observed_at, updated_by)
        SELECT pair, LOWER(TRIM(source)), rate, updated_at, COALESCE(updated_by, '')
        FROM fx_rates
        ON CONFLICT DO NOTHING;
    END IF;
END $$;

