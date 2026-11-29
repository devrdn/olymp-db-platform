package postgres

import (
	"context"
	"fmt"
	"math"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sequence implements contests.SequentialGate.
var _ contests.SequentialGate = (*Sequence)(nil)

// Sequence answers whether a question has opened yet in a sequential contest
// (§6.1.1). It only reads.
type Sequence struct {
	pool *pgxpool.Pool
}

// NewSequence returns the sequential-progression reader.
func NewSequence(pool *pgxpool.Pool) *Sequence {
	return &Sequence{pool: pool}
}

func (r *Sequence) querier(ctx context.Context) storage.Querier {
	return storage.QuerierFrom(ctx, r.pool)
}

// questionClosed is the condition that question alias is closed for the
// registration in parameter registration: answered correctly, or every attempt
// spent. One text for every statement that asks, so they cannot disagree.
func questionClosed(alias, registration string) string {
	return `(
		EXISTS (
			SELECT 1 FROM submissions s
			WHERE s.registration_id = ` + registration + ` AND s.question_id = ` + alias + `.id AND s.is_correct
		)
		OR (
			` + alias + `.max_attempts IS NOT NULL
			AND (SELECT COUNT(*) FROM submissions s2
			     WHERE s2.registration_id = ` + registration + ` AND s2.question_id = ` + alias + `.id) >= ` + alias + `.max_attempts
		)
	)`
}

// questionReached is the condition that position ord is at or below the
// highest one the registration in parameter registration reached: a rejudge
// reopened an earlier question, and what the participant had opened stays
// open. A registration never rejudged reached nothing. ord is a column.
func questionReached(ord, registration string) string {
	return `(` + ord + ` <= ` + reachedOrd(registration) + `)`
}

// reachedOrd is the registration's reached position, 0 when a rejudge never
// set one.
func reachedOrd(registration string) string {
	return `COALESCE((SELECT r.sequence_reached_ord FROM registrations r WHERE r.id = ` + registration + `), 0)`
}

// earlierClosed is the condition that every question of the contest in
// parameter contest ordered before position ord is closed for the
// registration, hidden ones included (§6.1.1). NOT EXISTS stops at the first
// unclosed question.
func earlierClosed(contest, ord, registration string) string {
	return `NOT EXISTS (
			SELECT 1 FROM questions earlier
			WHERE earlier.contest_id = ` + contest + ` AND earlier.ord < ` + ord + `
			  AND NOT ` + questionClosed("earlier", registration) + `
		)`
}

// questionReachable is the condition that question alias, of the contest in
// parameter contest, is one the registration's participant can see: visible
// and, when the boolean parameter sequential holds, closed, reached, or with
// every question before it closed, which is contests.Reader's notion of a
// question that is not locked.
func questionReachable(alias, contest, registration, sequential string) string {
	return `(` + alias + `.contest_id = ` + contest + ` AND ` + alias + `.is_visible AND (
		NOT ` + sequential + `
		OR ` + questionClosed(alias, registration) + `
		OR ` + questionReached(alias+".ord", registration) + `
		OR ` + earlierClosed(contest, alias+".ord", registration) + `
	))`
}

// OpenThroughOf is one statement whatever ids holds. Per registration it is
// the larger of the lowest question not closed and the reached position, or
// math.MaxInt when every question is closed. Hidden questions count
// (§6.1.1). The subqueries use the UNIQUE (registration_id, question_id,
// attempt_no) index on submissions, the UNIQUE (contest_id, ord) index on
// questions and the registrations primary key (CLAUDE.md rule 7).
func (r *Sequence) OpenThroughOf(ctx context.Context, contestID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	through := make(map[uuid.UUID]int, len(ids))
	if len(ids) == 0 {
		return through, nil
	}
	rows, err := r.querier(ctx).Query(ctx, `
		SELECT named.id,
		       (SELECT MIN(q.ord)
		        FROM questions q
		        WHERE q.contest_id = $1 AND NOT `+questionClosed("q", "named.id")+`),
		       `+reachedOrd("named.id")+`
		FROM unnest($2::uuid[]) AS named(id)`, contestID, ids)
	if err != nil {
		return nil, fmt.Errorf("find the open positions for contest %s: %w", contestID, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id      uuid.UUID
			lowest  *int
			reached int
		)
		if err := rows.Scan(&id, &lowest, &reached); err != nil {
			return nil, fmt.Errorf("scan the open positions for contest %s: %w", contestID, err)
		}
		if lowest == nil {
			through[id] = math.MaxInt
			continue
		}
		through[id] = max(*lowest, reached)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("find the open positions for contest %s: %w", contestID, err)
	}
	return through, nil
}
