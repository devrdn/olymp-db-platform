-- Forgets every reached position: a sequential contest locks again by the
-- answers alone.
SET lock_timeout = '5s';

ALTER TABLE registrations DROP COLUMN IF EXISTS sequence_reached_ord;
