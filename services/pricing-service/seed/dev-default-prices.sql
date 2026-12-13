-- Development price list for pricing-service (table: prices).
-- These rows keep the local stack's fees as they were before integer pricing:
-- 2.90% (290 basis points) + 30 minor units, for ETB. They are NOT production
-- prices: set real ones per currency (and per merchant, method and volume tier)
-- before going live. A currency with no row is refused, never priced by default.
--
-- Columns: merchant_id '' = platform default; payment_method '' = any method;
-- min_volume = rolling volume (minor units) from which the row applies;
-- rate_bps = basis points (1 bp = 0.01%); fixed_fee = minor units of currency.
INSERT INTO prices (merchant_id, currency, payment_method, min_volume, rate_bps, fixed_fee)
VALUES ('', 'ETB', '', 0, 290, 30)
ON CONFLICT (merchant_id, currency, payment_method, min_volume) DO NOTHING;
