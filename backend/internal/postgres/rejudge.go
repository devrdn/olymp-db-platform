package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Rejudge implements contests.RejudgeStore.
var _ contests.RejudgeStore = (*Rejudge)(nil)

// Rejudge reads the submissions a rejudge regrades and writes its decisions
// with the state derived from them.
type Rejudge struct {
	pool *pgxpool.Pool
}

// NewRejudge returns the rejudge store.
func NewRejudge(pool *pgxpool.Pool) *Rejudge {
	return &Rejudge{pool: pool}
}

func (r *Rejudge) querier(ctx context.Context) storage.Querier {
	return storage.QuerierFrom(ctx, r.pool)
}

// rejudgeScope is the submissions s a contests.RejudgeScope names: $1 the
// contest, then per axis whether it is whole ($2 registrations, $4 questions)
// and the list that names it otherwise ($3, $5). A list absent or empty
// matches nothing. The contest is the question's and, through
// submissions.contest_id, the registration's, so no list reaches another's
// rows.
const rejudgeScope = `
	FROM submissions s
	JOIN questions q ON q.id = s.question_id
	WHERE q.contest_id = $1 AND s.contest_id = $1
	  AND ($2::boolean OR s.registration_id = ANY($3::uuid[]))
	  AND ($4::boolean OR s.question_id = ANY($5::uuid[]))`

func scopeArgs(scope contests.RejudgeScope) []any {
	return []any{scope.ContestID, scope.AllRegistrations, scope.Registrations, scope.AllQuestions, scope.Questions}
}

// CountScope counts the submissions in scope.
func (r *Rejudge) CountScope(ctx context.Context, scope contests.RejudgeScope) (int, error) {
	var count int
	err := r.querier(ctx).QueryRow(ctx, `SELECT count(*)`+rejudgeScope, scopeArgs(scope)...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count the submissions to rejudge: %w", err)
	}
	return count, nil
}

// EachSubmission reads the scope a row at a time off the connection, so its
// memory is one submission whatever the scope holds (CLAUDE.md rule 12).
func (r *Rejudge) EachSubmission(ctx context.Context, scope contests.RejudgeScope, fn func(contests.RegradeInput) error) error {
	rows, err := r.querier(ctx).Query(ctx, `
		SELECT s.id, s.registration_id, s.question_id, s.attempt_no, s.value,
		       s.is_correct, s.points_awarded, s.after_solve`+rejudgeScope+`
		ORDER BY s.registration_id, s.question_id, s.attempt_no`, scopeArgs(scope)...)
	if err != nil {
		return fmt.Errorf("read the submissions to rejudge: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var in contests.RegradeInput
		if err := rows.Scan(&in.SubmissionID, &in.RegistrationID, &in.QuestionID, &in.AttemptNo, &in.Value,
			&in.IsCorrect, &in.PointsAwarded, &in.AfterSolve); err != nil {
			return fmt.Errorf("scan a submission to rejudge: %w", err)
		}
		if err := fn(in); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read the submissions to rejudge: %w", err)
	}
	return nil
}

// rejudgeRegistrations is the registrations r a contests.RejudgeScope names,
// by rejudgeScope's parameters, in the identifier order every rejudge locks
// them in: those with a submission in scope and, when $6 holds, the others
// its registration axis names too.
const rejudgeRegistrations = `
	SELECT r.id, u.full_name, r.total_score, r.sequence_reached_ord
	FROM registrations r
	JOIN users u ON u.id = r.user_id
	WHERE r.contest_id = $1 AND ($2::boolean OR r.id = ANY($3::uuid[]))
	  AND ($6::boolean OR EXISTS (SELECT 1` + rejudgeScope + ` AND s.registration_id = r.id))
	ORDER BY r.id`

func scanRejudgeRegistrations(into *[]contests.RejudgeRegistration) func(pgx.Rows) error {
	return func(rows pgx.Rows) error {
		for rows.Next() {
			var reg contests.RejudgeRegistration
			if err := rows.Scan(&reg.ID, &reg.FullName, &reg.TotalScore, &reg.SequenceReachedOrd); err != nil {
				return err
			}
			*into = append(*into, reg)
		}
		return rows.Err()
	}
}

// Registrations reads every registration a list names: the caller tells one
// that is not the contest's from one that only answered nothing in scope.
func (r *Rejudge) Registrations(ctx context.Context, scope contests.RejudgeScope) ([]contests.RejudgeRegistration, error) {
	rows, err := r.querier(ctx).Query(ctx, rejudgeRegistrations, append(scopeArgs(scope), !scope.AllRegistrations)...)
	if err != nil {
		return nil, fmt.Errorf("read the registrations to rejudge: %w", err)
	}
	defer rows.Close()
	var found []contests.RejudgeRegistration
	if err := scanRejudgeRegistrations(&found)(rows); err != nil {
		return nil, fmt.Errorf("read the registrations to rejudge: %w", err)
	}
	return found, nil
}

// endedByTheDatabase answers a statement PostgreSQL ended, by the statement
// timeout or to break a deadlock, as a rejudge that could not be carried out
// just now. Any other error passes through.
func endedByTheDatabase(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == queryCanceled || pgErr.Code == deadlockDetected) {
		return fmt.Errorf("%w: %w", contests.ErrRejudgeBusy, err)
	}
	return err
}

// Snapshot is a read-only repeatable-read transaction, which takes no lock a
// writer waits for.
func (r *Rejudge) Snapshot(ctx context.Context, read func(ctx context.Context) error) error {
	return endedByTheDatabase(storage.NewUnitOfWork(r.pool).ReadSnapshot(ctx, read))
}

// Apply answers for the whole transaction, whichever statement the database
// ended: the rejudge's own, the score recount's or the audit entry's.
func (r *Rejudge) Apply(ctx context.Context, write func(ctx context.Context) error) error {
	return endedByTheDatabase(storage.NewUnitOfWork(r.pool).Do(ctx, write))
}

// rejudgeLockWait bounds the wait for each registration's lock: longer than
// registrationLockWait, since a rejudge can afford to wait where an answer
// cannot.
const rejudgeLockWait = 5 * time.Second

// LockRegistrations locks in identifier order, the order every rejudge takes,
// so two of them over the same registrations queue instead of deadlocking.
func (r *Rejudge) LockRegistrations(ctx context.Context, scope contests.RejudgeScope) ([]contests.RejudgeRegistration, error) {
	if err := requireRegistrationTx(ctx); err != nil {
		return nil, err
	}
	var locked []contests.RejudgeRegistration
	err := lockRows(ctx, r.querier(ctx), rejudgeLockWait, contests.ErrRejudgeBusy, scanRejudgeRegistrations(&locked),
		rejudgeRegistrations+` FOR NO KEY UPDATE OF r`, append(scopeArgs(scope), false)...)
	if err != nil {
		return nil, fmt.Errorf("lock the registrations to rejudge: %w", err)
	}
	return locked, nil
}

// regradeArrays is changes as the parallel arrays the statements unnest, and
// the registrations they name, each once. arraysOf refuses a submission named
// twice: the statements join on it and would double or drop the row.
type regradeArrays struct {
	submissions, registrations, questions []uuid.UUID
	correct, afterSolve                   []bool
	points                                []int
	touched                               []uuid.UUID
}

func arraysOf(changes []contests.RegradedRow) (regradeArrays, error) {
	a := regradeArrays{
		submissions:   make([]uuid.UUID, len(changes)),
		registrations: make([]uuid.UUID, len(changes)),
		questions:     make([]uuid.UUID, len(changes)),
		correct:       make([]bool, len(changes)),
		afterSolve:    make([]bool, len(changes)),
		points:        make([]int, len(changes)),
	}
	seen, regraded := map[uuid.UUID]bool{}, make(map[uuid.UUID]bool, len(changes))
	for i, c := range changes {
		if regraded[c.SubmissionID] {
			return regradeArrays{}, fmt.Errorf("submission %s is regraded twice", c.SubmissionID)
		}
		regraded[c.SubmissionID] = true
		a.submissions[i], a.registrations[i], a.questions[i] = c.SubmissionID, c.RegistrationID, c.QuestionID
		a.correct[i], a.afterSolve[i], a.points[i] = c.IsCorrect, c.AfterSolve, c.PointsAwarded
		if !seen[c.RegistrationID] {
			seen[c.RegistrationID] = true
			a.touched = append(a.touched, c.RegistrationID)
		}
	}
	return a, nil
}

// touchedOf is the registrations of contest $2 among those $1 names, which
// every statement over a regrade's registrations reads through, so none
// reaches another contest's.
const touchedOf = `(SELECT own.id FROM registrations own WHERE own.id = ANY($1::uuid[]) AND own.contest_id = $2)`

// TotalsWith runs scoreTotal, the one formula RefreshScores writes, over the
// touched registrations' submissions with the changed rows' grades replaced.
func (r *Rejudge) TotalsWith(ctx context.Context, contestID uuid.UUID, changes []contests.RegradedRow) (map[uuid.UUID]int, error) {
	a, err := arraysOf(changes)
	if err != nil {
		return nil, err
	}
	totals := make(map[uuid.UUID]int, len(a.touched))
	if len(changes) == 0 {
		return totals, nil
	}
	rows, err := r.querier(ctx).Query(ctx, `
		SELECT s.registration_id, (`+scoreTotal("")+`)::int
		FROM (
			SELECT stored.registration_id, stored.question_id,
			       COALESCE(c.is_correct, stored.is_correct)         AS is_correct,
			       COALESCE(c.points_awarded, stored.points_awarded) AS points_awarded
			FROM submissions stored
			LEFT JOIN unnest($3::uuid[], $4::boolean[], $5::int[]) AS c(id, is_correct, points_awarded)
			       ON c.id = stored.id
			WHERE stored.registration_id IN `+touchedOf+`
		) s
		JOIN questions q ON q.id = s.question_id
		GROUP BY s.registration_id`,
		a.touched, contestID, a.submissions, a.correct, a.points)
	if err != nil {
		return nil, fmt.Errorf("total the regraded submissions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id    uuid.UUID
			total int
		)
		if err := rows.Scan(&id, &total); err != nil {
			return nil, fmt.Errorf("scan a regraded total: %w", err)
		}
		totals[id] = total
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("total the regraded submissions: %w", err)
	}
	return totals, nil
}

// WriteRegrade writes registrations, then submissions, then
// registration_activity. A regrade's UPDATE fires no trigger, so the blind
// mark and the counters the submissions insert trigger keeps are recounted
// here, by that trigger's definitions (monitoring_answers_inserted).
//
// The registrations' locks keep answers out but not a query's completion,
// which writes registration_activity and then clears a blind mark
// (monitoring_queries_completed). The activity rows are therefore locked
// before any submission is touched: taken in the completion's order, the two
// cannot deadlock, and a completion still uncommitted is waited for, where a
// blind mark judged without it would never be cleared.
func (r *Rejudge) WriteRegrade(ctx context.Context, contestID uuid.UUID, changes []contests.RegradedRow, reached map[uuid.UUID]int) error {
	if !storage.InTx(ctx) {
		return errors.New("writing a regrade must run inside a transaction")
	}
	a, err := arraysOf(changes)
	if err != nil {
		return err
	}
	querier := r.querier(ctx)

	if len(reached) > 0 {
		ids, ords := make([]uuid.UUID, 0, len(reached)), make([]int, 0, len(reached))
		for id, ord := range reached {
			ids, ords = append(ids, id), append(ords, ord)
		}
		var ours int
		if err := querier.QueryRow(ctx, `
			WITH named AS (
				SELECT r.id, t.ord
				FROM unnest($1::uuid[], $2::int[]) AS t(id, ord)
				JOIN registrations r ON r.id = t.id AND r.contest_id = $3
			), raised AS (
				UPDATE registrations r SET sequence_reached_ord = named.ord
				FROM named
				WHERE r.id = named.id AND COALESCE(r.sequence_reached_ord, 0) < named.ord
			)
			SELECT count(*) FROM named`, ids, ords, contestID).Scan(&ours); err != nil {
			return fmt.Errorf("raise the reached positions: %w", err)
		}
		if ours != len(reached) {
			return fmt.Errorf("reached positions for %d registrations, %d of them the contest's", len(reached), ours)
		}
	}
	if len(changes) == 0 {
		return nil
	}

	if _, err := querier.Exec(ctx, `
		SELECT 1 FROM registration_activity
		WHERE registration_id IN `+touchedOf+`
		ORDER BY registration_id
		FOR NO KEY UPDATE`, a.touched, contestID); err != nil {
		return fmt.Errorf("lock the answer counters: %w", err)
	}

	tag, err := querier.Exec(ctx, `
		UPDATE submissions s
		SET is_correct = c.is_correct, points_awarded = c.points_awarded, after_solve = c.after_solve
		FROM unnest($1::uuid[], $2::uuid[], $3::uuid[], $4::boolean[], $5::int[], $6::boolean[])
		     AS c(id, registration_id, question_id, is_correct, points_awarded, after_solve)
		JOIN registrations r ON r.id = c.registration_id AND r.contest_id = $7
		JOIN questions q ON q.id = c.question_id AND q.contest_id = $7
		WHERE s.id = c.id AND s.registration_id = c.registration_id AND s.question_id = c.question_id`,
		a.submissions, a.registrations, a.questions, a.correct, a.points, a.afterSolve, contestID)
	if err != nil {
		return fmt.Errorf("write the regraded submissions: %w", err)
	}
	// The counters below are recounted for the registrations the rows name;
	// a row filed under another registration would leave its own stale, and
	// one of another contest is not this rejudge's to write.
	if tag.RowsAffected() != int64(len(changes)) {
		return fmt.Errorf("regraded %d submissions, wrote %d: a row is gone, named under another registration or question, or not the contest's",
			len(changes), tag.RowsAffected())
	}

	// Every row of the touched registrations, not only the changed ones: one
	// definition applied to all of them, whatever a row carried before.
	if _, err := querier.Exec(ctx, `
		UPDATE submissions s SET blind = judged.blind
		FROM (
			SELECT n.id,
			       n.is_correct AND NOT EXISTS (
			           SELECT 1 FROM query_log ran
			           WHERE ran.registration_id = n.registration_id
			             AND ran.status = 'ok'
			             AND ran.executed_at >= COALESCE(n.previous, '-infinity')
			             AND ran.executed_at < n.submitted_at) AS blind
			FROM (
				SELECT a.id, a.registration_id, a.is_correct, a.submitted_at,
				       lag(a.submitted_at) OVER (PARTITION BY a.registration_id
				                                 ORDER BY a.submitted_at, a.id) AS previous
				FROM submissions a
				WHERE a.registration_id IN `+touchedOf+`
			) n
		) judged
		WHERE s.id = judged.id AND s.blind <> judged.blind`, a.touched, contestID); err != nil {
		return fmt.Errorf("recount the blind answers: %w", err)
	}

	if _, err := querier.Exec(ctx, `
		UPDATE registration_activity a
		SET correct = t.correct, wrong = t.wrong, blind = t.blind, last_answer_at = t.last_at
		FROM (
			SELECT s.registration_id,
			       count(*) FILTER (WHERE s.is_correct)                        AS correct,
			       count(*) FILTER (WHERE NOT s.is_correct AND NOT s.after_solve) AS wrong,
			       count(*) FILTER (WHERE s.blind)                             AS blind,
			       max(s.submitted_at)                                         AS last_at
			FROM submissions s
			WHERE s.registration_id IN `+touchedOf+`
			GROUP BY s.registration_id
		) t
		WHERE a.registration_id = t.registration_id`, a.touched, contestID); err != nil {
		return fmt.Errorf("recount the answer counters: %w", err)
	}
	return nil
}
