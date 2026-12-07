-- Existing candles retain NULL until IV data is ingested.
BEGIN;

ALTER TABLE lab.option_candles ADD COLUMN iv DOUBLE PRECISION;

COMMIT;
