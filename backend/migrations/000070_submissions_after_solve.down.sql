-- Forgets which attempts followed a solve: they read as wrong again, and
-- registration_activity.wrong leaves them out until its next recount.
SET lock_timeout = '5s';

ALTER TABLE submissions DROP COLUMN IF EXISTS after_solve;
