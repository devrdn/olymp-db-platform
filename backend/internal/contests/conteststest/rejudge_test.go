package conteststest

import (
	"context"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/google/uuid"
)

func TestRejudgeHonoursTheStoreContract(t *testing.T) {
	RejudgeStoreContract(t, func(t *testing.T, run func(context.Context, RejudgeTarget)) {
		questions, submissions, registrations := NewQuestions(), NewSubmissions(), NewRegistrations()
		submissions.Clock = func() time.Time { return FixtureNow }
		registrations.Scores = NewScores(questions, submissions)
		run(inUnitOfWork(), RejudgeTarget{
			Store:         NewRejudge(questions, submissions, registrations, NewSequentialProgress(questions, submissions), &UnitOfWork{}),
			Registrations: registrations,
			Questions:     questions,
			Submissions:   submissions,
			ContestID:     uuid.New(),
			NewRegistration: func(contestID uuid.UUID, name string) uuid.UUID {
				return registrations.Put(contests.Participant{
					ContestID: contestID, UserID: uuid.New(), Login: name, FullName: name,
				}).ID
			},
			NewContest: uuid.New,
			Now:        submissions.Clock,
		})
	})
}
