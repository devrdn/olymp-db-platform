package conteststest

import (
	"context"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/rbac"
	"github.com/google/uuid"
)

// inUnitOfWork carries the fixture's transaction marker, which the
// transaction-only fakes require.
func inUnitOfWork() context.Context {
	return context.WithValue(context.Background(), txKey{}, true)
}

func TestSubmissionsHonoursTheRepositoryContract(t *testing.T) {
	SubmissionRepositoryContract(t, func(t *testing.T, run func(context.Context, SubmissionTarget)) {
		repo := NewSubmissions()
		repo.Clock = func() time.Time { return FixtureNow }
		run(context.Background(), SubmissionTarget{
			Repo:           repo,
			RegistrationID: uuid.New(),
			QuestionID:     uuid.New(),
			Now:            repo.Clock,
		})
	})
}

func TestRegistrationsHonoursTheRepositoryContract(t *testing.T) {
	RegistrationRepositoryContract(t, func(t *testing.T, run func(context.Context, RegistrationTarget)) {
		type account struct {
			login, fullName, email string
			verifiedAt             *time.Time
		}
		var (
			accounts = map[uuid.UUID]account{}
			admins   = map[uuid.UUID]bool{}
		)
		repo := NewRegistrations()
		repo.Clock = func() time.Time { return FixtureNow }
		repo.Accounts = func(_ context.Context, id uuid.UUID) (string, string) {
			return accounts[id].login, accounts[id].fullName
		}
		repo.Emails = func(_ context.Context, id uuid.UUID) (string, *time.Time) {
			return accounts[id].email, accounts[id].verifiedAt
		}
		known := map[uuid.UUID]bool{}
		repo.ContestExists = func(id uuid.UUID) bool { return known[id] }
		repo.UserExists = func(id uuid.UUID) bool {
			_, ok := accounts[id]
			return ok
		}
		repo.Permissions = func(_ context.Context, id uuid.UUID) []string {
			if admins[id] {
				return []string{rbac.PermissionContestAdminAll}
			}
			return nil
		}
		questions, submissions := NewQuestions(), NewSubmissions()
		repo.Scores = NewScores(questions, submissions)
		run(inUnitOfWork(), RegistrationTarget{
			Repo: repo,
			NewUser: func(login, fullName string) uuid.UUID {
				id := uuid.New()
				accounts[id] = account{login: login, fullName: fullName}
				return id
			},
			NewUserWithEmail: func(login, email string, verified bool) uuid.UUID {
				id := uuid.New()
				a := account{login: login, fullName: login, email: email}
				if verified {
					at := FixtureNow
					a.verifiedAt = &at
				}
				accounts[id] = a
				return id
			},
			NewContest: func() uuid.UUID {
				id := uuid.New()
				known[id] = true
				return id
			},
			GrantAdminAll: func(user uuid.UUID) { admins[user] = true },
			RecordWork:    repo.PutWork,
			Now:           repo.Clock,
			Answer: func(contest, registration uuid.UUID, a ScoredAnswer) {
				q := questions.Put(contests.Question{ContestID: contest, Kind: contests.KindText, Points: a.Points, IsBonus: a.Bonus})
				if _, err := submissions.Insert(context.Background(), contests.SubmissionRequest{
					RegistrationID: registration, QuestionID: q.ID, IsCorrect: a.Correct, Points: a.Awarded,
					Deadline: time.Now().Add(time.Hour),
				}); err != nil {
					t.Fatalf("record an answer: %v", err)
				}
			},
		})
	})
}

func TestQuestionsHonoursTheRepositoryContract(t *testing.T) {
	QuestionRepositoryContract(t, func(t *testing.T, run func(context.Context, QuestionTarget)) {
		repo := NewQuestions()
		known := map[uuid.UUID]bool{}
		repo.ContestExists = func(id uuid.UUID) bool { return known[id] }
		run(inUnitOfWork(), QuestionTarget{
			Repo: repo, Visible: repo,
			NewContest: func() uuid.UUID {
				id := uuid.New()
				known[id] = true
				return id
			},
			Outside: context.Background(),
		})
	})
}

func TestContestsHonoursTheRepositoryContract(t *testing.T) {
	ContestRepositoryContract(t, func(t *testing.T, run func(context.Context, ContestTarget)) {
		var (
			repo          = NewContests()
			managers      = NewManagers()
			registrations = NewRegistrations()
			policies      = NewPolicies()
		)
		repo.Clock = func() time.Time { return FixtureNow }
		repo.Rosters(managers, registrations)
		repo.ModesFrom(policies)
		run(
			inUnitOfWork(),
			ContestTarget{
				Repo:    repo,
				NewUser: uuid.New,
				Appoint: func(contest, user uuid.UUID, role rbac.ContestRole) {
					if err := managers.Grant(context.Background(), contests.Manager{
						ContestID: contest, UserID: user, Role: role, GrantedBy: user,
					}); err != nil {
						t.Fatalf("Grant() = %v", err)
					}
				},
				Register: func(contest, user uuid.UUID) {
					if _, err := registrations.Add(context.Background(), contest, user); err != nil {
						t.Fatalf("Add() = %v", err)
					}
				},
				Registrations: registrations,
				Outside:       context.Background(),
				Now:           repo.Clock,
				SavePolicy: func(p contests.SQLPolicy) {
					if err := policies.Save(context.Background(), p); err != nil {
						t.Fatalf("Save() = %v", err)
					}
				},
			})
	})
}

func TestManagersHonoursTheRepositoryContract(t *testing.T) {
	ManagerRepositoryContract(t, func(t *testing.T, run func(context.Context, ManagerTarget)) {
		type account struct{ login, fullName string }
		accounts := map[uuid.UUID]account{}
		repo := NewManagers()
		repo.Clock = func() time.Time { return FixtureNow }
		repo.Accounts = func(_ context.Context, id uuid.UUID) (string, string) {
			return accounts[id].login, accounts[id].fullName
		}
		run(context.Background(), ManagerTarget{
			Repo: repo,
			NewUser: func(login, fullName string) uuid.UUID {
				id := uuid.New()
				accounts[id] = account{login, fullName}
				return id
			},
			NewContest: uuid.New,
			Now:        repo.Clock,
		})
	})
}

func TestAttemptsHonoursTheStoreContract(t *testing.T) {
	AttemptStoreContract(t, func(t *testing.T, run func(context.Context, AttemptTarget)) {
		questions := NewQuestions()
		submissions := NewSubmissions()
		submissions.Clock = func() time.Time { return FixtureNow }
		run(inUnitOfWork(), AttemptTarget{
			Store:           NewAttempts(submissions),
			Questions:       questions,
			Submissions:     submissions,
			ContestID:       uuid.New(),
			RegistrationID:  uuid.New(),
			NewRegistration: uuid.New,
			Now:             submissions.Clock,
		})
	})
}

func TestSequentialProgressHonoursTheGateContract(t *testing.T) {
	SequentialGateContract(t, func(t *testing.T, run func(context.Context, SequenceTarget)) {
		questions := NewQuestions()
		submissions := NewSubmissions()
		submissions.Clock = func() time.Time { return FixtureNow }
		gate := NewSequentialProgress(questions, submissions)
		run(inUnitOfWork(), SequenceTarget{
			Gate:            gate,
			Reach:           func(_ context.Context, registrationID uuid.UUID, ord int) { gate.Reach(registrationID, ord) },
			Questions:       questions,
			Submissions:     submissions,
			ContestID:       uuid.New(),
			RegistrationID:  uuid.New(),
			NewRegistration: uuid.New,
			NewContest:      uuid.New,
			Now:             submissions.Clock,
		})
	})
}

func TestStoriesHonoursTheRepositoryContract(t *testing.T) {
	StoryRepositoryContract(t, func(t *testing.T, run func(context.Context, StoryTarget)) {
		repo := NewStories()
		repo.Clock = func() time.Time { return FixtureNow }
		known := map[uuid.UUID]bool{}
		repo.ContestExists = func(id uuid.UUID) bool { return known[id] }
		run(context.Background(), StoryTarget{
			Repo: repo,
			Text: repo,
			NewContest: func() uuid.UUID {
				id := uuid.New()
				known[id] = true
				return id
			},
			Now: repo.Clock,
		})
	})
}

func TestSchemaNotesHonoursTheRepositoryContract(t *testing.T) {
	SchemaNotesRepositoryContract(t, func(t *testing.T, run func(context.Context, SchemaNotesTarget)) {
		repo := NewSchemaNotes()
		repo.Clock = func() time.Time { return FixtureNow }
		known := map[uuid.UUID]bool{}
		repo.ContestExists = func(id uuid.UUID) bool { return known[id] }
		run(context.Background(), SchemaNotesTarget{
			Repo: repo,
			Text: repo,
			NewContest: func() uuid.UUID {
				id := uuid.New()
				known[id] = true
				return id
			},
			Now: repo.Clock,
		})
	})
}

func TestLanguagesHonoursTheCatalogContract(t *testing.T) {
	LanguageCatalogContract(t, func(t *testing.T, run func(context.Context, LanguageTarget)) {
		catalog := NewLanguages()
		run(context.Background(), LanguageTarget{
			Catalog: catalog,
			Add: func(l contests.Language) {
				catalog.Available = append(catalog.Available, l)
			},
			Retire: func(code string) {
				for i := range catalog.Available {
					if catalog.Available[i].Code == code {
						catalog.Available[i].IsActive = false
					}
				}
			},
		})
	})
}

func TestPoliciesHonoursTheStoreContract(t *testing.T) {
	PolicyStoreContract(t, func(t *testing.T, run func(context.Context, PolicyTarget)) {
		store := NewPolicies()
		store.Clock = func() time.Time { return FixtureNow }
		known := map[uuid.UUID]bool{}
		store.ContestExists = func(id uuid.UUID) bool { return known[id] }
		run(context.Background(), PolicyTarget{
			Store: store,
			NewContest: func() uuid.UUID {
				id := uuid.New()
				known[id] = true
				return id
			},
			NewUser: uuid.New,
			Now:     store.Clock,
		})
	})
}
