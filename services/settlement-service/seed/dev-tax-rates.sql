-- Development VAT table for settlement statements (table: tax_rates).
-- Statements show the VAT contained in platform fees, at the rate for the
-- merchant's country in force on the period's last day. A country with no row
-- gets no statement (422), never a guessed rate.
--
-- Standard VAT rates for the countries of the local test merchants. Confirm
-- each rate, and the date it took effect, with a tax adviser before production
-- statements are issued; add a new row (later effective_from) when a rate changes.
-- rate_bps: basis points (1500 = 15%).
INSERT INTO tax_rates (country, effective_from, rate_bps) VALUES
  ('ET', '2000-01-01', 1500), -- Ethiopia VAT 15%
  ('KE', '2000-01-01', 1600)  -- Kenya VAT 16%
ON CONFLICT (country, effective_from) DO NOTHING;
