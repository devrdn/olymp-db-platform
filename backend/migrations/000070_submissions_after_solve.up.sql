-- An attempt a rejudge found to follow the one that solved its question:
-- kept, and counted as neither correct nor wrong. Only a rejudge sets it. A
-- constant default makes this metadata only: no rewrite of the table.
SET lock_timeout = '5s';

ALTER TABLE submissions ADD COLUMN after_solve boolean NOT NULL DEFAULT false;

COMMENT ON COLUMN submissions.after_solve IS
    'Set by a rejudge on an attempt that follows the one that solved the question: neither correct nor wrong.';
