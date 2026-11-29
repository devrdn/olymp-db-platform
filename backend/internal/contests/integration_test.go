package contests_test

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"testing"

	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
	"github.com/devrdn/olymp-db-platform/backend/internal/rbac"
	"github.com/google/uuid"
)

// The audit write must sit inside the unit of work: after the commit it can be
// lost, before it can outlive a rollback. Nothing enforces that at a new call
// site, so every mutating operation is asserted here. They run in sequence
// because that is the only order in which all of them are legal.
func TestEveryChangeIsRecordedInsideItsTransaction(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	actor := uuid.New()
	c := f.SeedPublishableContest()
	staff := f.AddUser("t.manager")
	// Never staff: a former manager cannot be added to the roster.
	listed := f.AddUser("t.listed")
	student := f.AddUser("s.popescu")
	rival := f.AddUser("a.ionescu")
	doomed := f.SeedContest(contests.StatusDraft)

	var added contests.Question
	var enrolled contests.Participant

	operations := []struct {
		name string
		run  func() error
	}{
		{"Create", func() error {
			_, err := f.Service.Create(ctx, contests.CreateCommand{
				ActorID:      actor,
				Languages:    []contests.ContestLanguage{{Code: "en", IsDefault: true}},
				Translations: []contests.Translation{{Lang: "en", Title: "A Second Case"}},
			})
			return err
		}},
		// Opens signup for Enroll below; it cannot change once running.
		{"Update", func() error {
			_, err := f.Service.Update(ctx, contests.UpdateCommand{
				ActorID:   actor,
				ContestID: c.ID,
				Patch: contests.Patch{
					Enrollment: contests.EnrollmentOpen,
				},
			})
			return err
		}},
		{"SetLanguages", func() error {
			return f.Service.SetLanguages(ctx, actor, c.ID, nil,
				[]contests.ContestLanguage{{Code: "en", IsDefault: true}})
		}},
		{"SetTranslations", func() error {
			return f.Service.SetTranslations(ctx, actor, c.ID, nil,
				[]contests.Translation{{Lang: "en", Title: "The Library Murder"}})
		}},
		{"SetStory", func() error {
			_, err := f.Service.SetStory(ctx, actor, c.ID, nil, map[string]string{"en": "A body in the stacks."})
			return err
		}},
		{"AddQuestion", func() error {
			var err error
			added, err = f.Service.AddQuestion(ctx, contests.QuestionCommand{
				ActorID:   actor,
				ContestID: c.ID,
				Kind:      contests.KindText,
				Points:    5,
				Texts:     map[string]contests.QuestionText{"en": {BodyMD: "Where was the key?"}},
			})
			return err
		}},
		{"SaveQuestion", func() error {
			_, err := f.Service.SaveQuestion(ctx, contests.SaveQuestionCommand{
				ActorID:    actor,
				ContestID:  c.ID,
				QuestionID: added.ID,
				Kind:       contests.KindText,
				Points:     7,
				Texts:      map[string]contests.QuestionText{"en": {BodyMD: "Where was the second key?"}},
				Answers:    []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "under the mat"}},
			})
			return err
		}},
		{"ReorderQuestions", func() error {
			existing, err := f.Service.Questions(ctx, c.ID)
			if err != nil {
				return err
			}
			order := make([]uuid.UUID, 0, len(existing))
			for _, q := range existing {
				order = append(order, q.ID)
			}
			return f.Service.ReorderQuestions(ctx, actor, c.ID, nil, order)
		}},
		{"DeleteQuestion", func() error {
			return f.Service.DeleteQuestion(ctx, actor, c.ID, nil, added.ID)
		}},
		{"SetPolicy", func() error {
			return f.Service.SetPolicy(ctx, actor, c.ID, nil, contests.SQLPolicy{
				ContestID:      c.ID,
				Mode:           contests.ModeReadOnly,
				DiskQuotaRatio: 2,
			})
		}},
		{"GrantManager", func() error {
			return f.Service.GrantManager(ctx, actor, c.ID, staff.ID, rbac.RoleManager)
		}},
		{"RevokeManager", func() error {
			return f.Service.RevokeManager(ctx, actor, c.ID, staff.ID)
		}},
		{"AddParticipants", func() error {
			_, err := f.Service.AddParticipants(ctx, contests.AddParticipantsCommand{
				ActorID:   actor,
				ContestID: c.ID,
				Logins:    []string{listed.Login},
			})
			return err
		}},
		{"RemoveParticipant", func() error {
			return f.Service.RemoveParticipant(ctx, actor, c.ID, listed.ID)
		}},
		{"Transition", func() error {
			return f.Service.Transition(ctx, actor, c.ID, contests.StatusPublished)
		}},
		{"Enroll", func() error {
			var err error
			enrolled, err = f.Service.Enroll(ctx, contests.EnrollCommand{
				UserID:    student.ID,
				ContestID: c.ID,
				Address:   netip.MustParseAddr("10.20.30.40"),
			})
			return err
		}},
		{"Enroll another participant", func() error {
			_, err := f.Service.Enroll(ctx, contests.EnrollCommand{
				UserID:    rival.ID,
				ContestID: c.ID,
				Address:   netip.MustParseAddr("10.20.30.41"),
			})
			return err
		}},
		{"Transition to running", func() error {
			return f.Service.Transition(ctx, actor, c.ID, contests.StatusRunning)
		}},
		// Only the first answer changes something the trail records: the
		// participant's start.
		{"Submit, the first answer", func() error {
			running, err := f.Contests.ByID(ctx, c.ID)
			if err != nil {
				return err
			}
			questions, err := f.Service.Questions(ctx, c.ID)
			if err != nil {
				return err
			}
			_, err = f.Service.Submit(ctx, contests.SubmitCommand{
				Participant: enrolled, Contest: running, QuestionID: questions[0].ID, Value: "the butler",
			})
			return err
		}},
		{"SaveAnswers", func() error {
			questions, err := f.Service.Questions(ctx, c.ID)
			if err != nil {
				return err
			}
			_, err = f.Service.SaveAnswers(ctx, contests.SaveAnswersCommand{
				ActorID: actor, ContestID: c.ID, QuestionID: questions[0].ID,
				Answers: append(slices.Clone(questions[0].Answers), contests.Answer{MatchKind: contests.MatchExactCI, Value: "the gardener"}),
			})
			return err
		}},
		{"ApplyRejudge", func() error {
			scope := contests.RejudgeScope{ContestID: c.ID, AllRegistrations: true, AllQuestions: true}
			plan, err := f.Service.PreviewRejudge(ctx, contests.RejudgeCommand{Scope: scope})
			if err != nil {
				return err
			}
			_, err = f.Service.ApplyRejudge(ctx, contests.RejudgeCommand{ActorID: actor, Scope: scope, PlanDigest: plan.Digest})
			return err
		}},
		{"DisqualifyParticipant", func() error {
			return f.Service.DisqualifyParticipant(ctx, actor, c.ID, rival.ID)
		}},
		// Finishes the participant the first answer started, whose entry
		// must share the move's transaction too.
		{"Transition to finished", func() error {
			return f.Service.Transition(ctx, actor, c.ID, contests.StatusFinished)
		}},
		{"Delete", func() error {
			return f.Service.Delete(ctx, actor, doomed.ID)
		}},
	}

	for _, operation := range operations {
		name, run := operation.name, operation.run
		entries, loose := len(f.Audit.Entries), len(f.Audit.Loose)

		if err := run(); err != nil {
			t.Errorf("%s returned error: %v", name, err)
			continue
		}

		switch {
		case len(f.Audit.Entries) == entries:
			t.Errorf("%s changed something and recorded nothing", name)
		case len(f.Audit.Loose) != loose:
			t.Errorf("%s recorded outside the transaction: %v", name, f.Audit.Loose[loose:])
		}
	}
}

// A refusal changes nothing to be atomic with, and a rollback must not lose
// the record of the attempt.
func TestARefusalIsRecordedWithoutATransaction(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedPublishableContest()
	student := f.AddUser("s.popescu")

	if _, err := f.Service.Update(ctx, contests.UpdateCommand{
		ActorID:   uuid.New(),
		ContestID: c.ID,
		Patch: contests.Patch{
			Enrollment:   contests.EnrollmentOpen,
			AllowedCIDRs: []netip.Prefix{netip.MustParsePrefix("10.20.0.0/16")},
		},
	}); err != nil {
		t.Fatalf("Update() = %v", err)
	}
	if err := f.Service.Transition(ctx, uuid.New(), c.ID, contests.StatusPublished); err != nil {
		t.Fatalf("Transition() = %v", err)
	}

	_, err := f.Service.Enroll(ctx, contests.EnrollCommand{
		UserID:    student.ID,
		ContestID: c.ID,
		Address:   netip.MustParseAddr("203.0.113.7"),
	})

	if err == nil {
		t.Fatal("Enroll from an address outside the contest's networks succeeded")
	}
	if len(f.Audit.Loose) != 1 || f.Audit.Loose[0].Action != audit.ActionContestAccessDenied {
		t.Errorf("entries recorded outside a transaction = %v, want one refusal", f.Audit.Loose)
	}
}

// Transition checks, runs the publish gate, then writes; the write must be
// conditional on the status it checked, or a gate that passed against a stale
// state lets a contest with no story start.
func TestTwoTransitionsRaceAndOnlyOneWins(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	actor := uuid.New()
	c := f.SeedPublishableContest()

	if err := f.Service.Transition(ctx, actor, c.ID, contests.StatusPublished); err != nil {
		t.Fatalf("Transition() to published = %v", err)
	}

	// The second caller holds a snapshot taken before the first committed.
	f.Contests.SetStatusRaces(contests.StatusRunning)

	err := f.Service.Transition(ctx, actor, c.ID, contests.StatusRunning)

	if !errors.Is(err, contests.ErrStatusChanged) {
		t.Errorf("Transition() = %v, want it to refuse a status that moved underneath it", err)
	}
}

func TestATransitionThatWasNotRacedStillLands(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedPublishableContest()

	if err := f.Service.Transition(ctx, uuid.New(), c.ID, contests.StatusPublished); err != nil {
		t.Fatalf("Transition() = %v", err)
	}

	stored, err := f.Contests.ByID(ctx, c.ID)
	if err != nil {
		t.Fatalf("ByID() = %v", err)
	}
	if stored.Status != contests.StatusPublished {
		t.Errorf("status = %q, want published", stored.Status)
	}
}

// A write refused because the contest changed since it was read records
// nothing: the trail says what happened, not what was attempted.
func TestARefusedConditionalWriteRecordsNothing(t *testing.T) {
	ctx := context.Background()
	actor := uuid.New()
	for name, tc := range map[string]struct {
		status string
		write  func(f *conteststest.Fixture, id uuid.UUID) error
	}{
		"Update": {contests.StatusDraft, func(f *conteststest.Fixture, id uuid.UUID) error {
			_, err := f.Service.Update(ctx, contests.UpdateCommand{
				ActorID: actor, ContestID: id, Patch: contests.Patch{LeaderboardNames: contests.LeaderboardNamesFullName},
			})
			return err
		}},
		"ExtendGrace": {contests.StatusFinished, func(f *conteststest.Fixture, id uuid.UUID) error {
			_, err := f.Service.ExtendGrace(ctx, actor, id, conteststest.FixtureDefaultGraceMin+60)
			return err
		}},
		"SetPrizePlaces": {contests.StatusRunning, func(f *conteststest.Fixture, id uuid.UUID) error {
			_, err := f.Service.SetPrizePlaces(ctx, actor, id, nil, contests.PrizePlaces{First: 1})
			return err
		}},
		"SetArchiveSettings": {contests.StatusFinished, func(f *conteststest.Fixture, id uuid.UUID) error {
			_, err := f.Service.SetArchiveSettings(ctx, actor, id, nil, contests.ArchiveSettings{
				Visibility: contests.VisibilityOpen, ArchiveTasks: true,
			})
			return err
		}},
		"Transition": {contests.StatusFinished, func(f *conteststest.Fixture, id uuid.UUID) error {
			return f.Service.Transition(ctx, actor, id, contests.StatusArchived)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := conteststest.NewFixture()
			c := f.SeedContest(tc.status)
			entries := len(f.Audit.Entries)
			f.Contests.RacesAnEdit()

			err := tc.write(f, c.ID)

			if !errors.Is(err, contests.ErrContestChanged) {
				t.Fatalf("%s() = %v, want ErrContestChanged", name, err)
			}
			if got := len(f.Audit.Entries); got != entries {
				t.Errorf("audit entries = %d, want %d: a refused write records nothing", got, entries)
			}
		})
	}
}

// Every change to what the publish gate reads beside the contest row moves
// the row's version, so a publish or start decided before it is refused.
func TestEveryContentEditTheGateReadsMovesTheContestVersion(t *testing.T) {
	ctx := context.Background()
	actor := uuid.New()
	for name, edit := range map[string]func(f *conteststest.Fixture, c contests.Contest, q contests.Question) error{
		"SetLanguages": func(f *conteststest.Fixture, c contests.Contest, _ contests.Question) error {
			return f.Service.SetLanguages(ctx, actor, c.ID, nil, []contests.ContestLanguage{{Code: "en", IsDefault: true}})
		},
		"SetTranslations": func(f *conteststest.Fixture, c contests.Contest, _ contests.Question) error {
			return f.Service.SetTranslations(ctx, actor, c.ID, nil, []contests.Translation{{Lang: "en", Title: "Renamed"}})
		},
		"SetStory": func(f *conteststest.Fixture, c contests.Contest, _ contests.Question) error {
			_, err := f.Service.SetStory(ctx, actor, c.ID, nil, map[string]string{"en": "Another body."})
			return err
		},
		"AddQuestion": func(f *conteststest.Fixture, c contests.Contest, _ contests.Question) error {
			_, err := f.Service.AddQuestion(ctx, contests.QuestionCommand{ActorID: actor, ContestID: c.ID, Points: 5})
			return err
		},
		"SaveQuestion": func(f *conteststest.Fixture, c contests.Contest, q contests.Question) error {
			_, err := f.Service.SaveQuestion(ctx, contests.SaveQuestionCommand{
				ActorID: actor, ContestID: c.ID, QuestionID: q.ID, Kind: q.Kind, Points: q.Points + 1,
				Texts: q.Texts, Answers: q.Answers,
			})
			return err
		},
		"SaveAnswers": func(f *conteststest.Fixture, c contests.Contest, q contests.Question) error {
			_, err := f.Service.SaveAnswers(ctx, contests.SaveAnswersCommand{
				ActorID: actor, ContestID: c.ID, QuestionID: q.ID,
				Answers: append(slices.Clone(q.Answers), contests.Answer{MatchKind: contests.MatchExact, Value: "another"}),
			})
			return err
		},
		"DeleteQuestion": func(f *conteststest.Fixture, c contests.Contest, q contests.Question) error {
			return f.Service.DeleteQuestion(ctx, actor, c.ID, nil, q.ID)
		},
		"ReorderQuestions": func(f *conteststest.Fixture, c contests.Contest, q contests.Question) error {
			return f.Service.ReorderQuestions(ctx, actor, c.ID, nil, []uuid.UUID{q.ID})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := conteststest.NewFixture()
			c := f.SeedPublishableContest()
			questions, err := f.Questions.List(ctx, c.ID)
			if err != nil || len(questions) != 1 {
				t.Fatalf("List() = %d questions, %v, want the seeded one", len(questions), err)
			}

			before, _ := f.Contests.ByID(ctx, c.ID)

			if err := edit(f, c, questions[0]); err != nil {
				t.Fatalf("%s() = %v", name, err)
			}

			if got, _ := f.Contests.ByID(ctx, c.ID); got.Version == before.Version {
				t.Errorf("Version = %d after %s(), want it moved", got.Version, name)
			}
		})
	}
}
