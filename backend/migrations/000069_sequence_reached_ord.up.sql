-- The highest question position a participant reached in a sequential
-- contest, kept open after a rejudge reopens an earlier one. Null for every
-- registration a rejudge never touched: nothing changes for them.
SET lock_timeout = '5s';

ALTER TABLE registrations ADD COLUMN sequence_reached_ord integer CHECK (sequence_reached_ord >= 1);
