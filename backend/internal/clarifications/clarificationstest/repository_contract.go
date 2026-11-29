package clarificationstest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/clarifications"
	"github.com/google/uuid"
)

// Participant is a registration a contract target made, with the account
// holding it.
type Participant struct {
	Registration    uuid.UUID
	Login, FullName string
}

// Target is one fresh store for a contract case, with ways to make what the
// store checks against.
type Target struct {
	Repo       clarifications.Repository
	NewContest func() uuid.UUID
	// NewParticipant registers a new account in contest.
	NewParticipant func(contest uuid.UUID) Participant
	// NewQuestion adds a visible question after the contest's others.
	NewQuestion func(contest uuid.UUID) uuid.UUID
	// NewHiddenQuestion adds a hidden one after them.
	NewHiddenQuestion func(contest uuid.UUID) uuid.UUID
	// Close records registration's correct answer to question.
	Close func(registration, question uuid.UUID)
	// Reach sets the highest position registration reached, which keeps
	// those questions reachable whatever the answers say.
	Reach func(registration uuid.UUID, ord int)
	// NewStaff stores an account that may answer, and returns its login.
	NewStaff func() (uuid.UUID, string)
	// Now is a whole second the store accepts; cases add to it.
	Now time.Time
}

// RepositoryContract is what every clarifications.Repository must do. each
// prepares a fresh target and runs the case against it.
func RepositoryContract(t *testing.T, each func(t *testing.T, run func(context.Context, Target))) {
	t.Helper()
	for _, c := range repositoryCases {
		t.Run(c.name, func(t *testing.T) {
			each(t, func(ctx context.Context, target Target) { c.run(t, ctx, target) })
		})
	}
}

var repositoryCases = []struct {
	name string
	run  func(t *testing.T, ctx context.Context, target Target)
}{
	{"an ask returns what it stored", func(t *testing.T, ctx context.Context, x Target) {
		contest := x.NewContest()
		p := x.NewParticipant(contest)
		question := x.NewQuestion(contest)
		asked := ask(t, ctx, x, contest, p.Registration, &question, "Is NULL a colour?", x.Now)
		if asked.ID == uuid.Nil || asked.ContestID != contest || asked.RegistrationID != p.Registration ||
			asked.QuestionID == nil || *asked.QuestionID != question || asked.Body != "Is NULL a colour?" ||
			!asked.CreatedAt.Equal(x.Now) || asked.Answer != nil {
			t.Fatalf("Ask returned %+v", asked)
		}
	}},
	{"a question names only a question of its own contest", func(t *testing.T, ctx context.Context, x Target) {
		contest, other := x.NewContest(), x.NewContest()
		p := x.NewParticipant(contest)
		foreign := x.NewQuestion(other)
		_, err := x.Repo.Ask(ctx, clarifications.Clarification{
			ContestID: contest, RegistrationID: p.Registration, QuestionID: &foreign, Body: "b", CreatedAt: x.Now,
		}, 20, false)
		if !errors.Is(err, clarifications.ErrQuestionNotFound) {
			t.Fatalf("asking about another contest's question = %v, want ErrQuestionNotFound", err)
		}
		missing := uuid.New()
		_, err = x.Repo.Ask(ctx, clarifications.Clarification{
			ContestID: contest, RegistrationID: p.Registration, QuestionID: &missing, Body: "b", CreatedAt: x.Now,
		}, 20, false)
		if !errors.Is(err, clarifications.ErrQuestionNotFound) {
			t.Fatalf("asking about a question that does not exist = %v, want ErrQuestionNotFound", err)
		}
	}},
	{"a question names only a question its asker can reach", func(t *testing.T, ctx context.Context, x Target) {
		contest := x.NewContest()
		p := x.NewParticipant(contest)
		first, second := x.NewQuestion(contest), x.NewQuestion(contest)
		hidden := x.NewHiddenQuestion(contest)
		askAbout := func(question uuid.UUID, sequential bool) error {
			_, err := x.Repo.Ask(ctx, clarifications.Clarification{
				ContestID: contest, RegistrationID: p.Registration, QuestionID: &question, Body: "b", CreatedAt: x.Now,
			}, 20, sequential)
			return err
		}
		if err := askAbout(hidden, false); !errors.Is(err, clarifications.ErrQuestionNotFound) {
			t.Fatalf("asking about a hidden question = %v, want ErrQuestionNotFound", err)
		}
		if err := askAbout(second, true); !errors.Is(err, clarifications.ErrQuestionNotFound) {
			t.Fatalf("asking about a question a sequential contest has not reached = %v, want ErrQuestionNotFound", err)
		}
		if err := askAbout(first, true); err != nil {
			t.Fatalf("asking about the question reached: %v", err)
		}
		if err := askAbout(second, false); err != nil {
			t.Fatalf("asking about any visible question of a contest in any order: %v", err)
		}
		x.Close(p.Registration, first)
		if err := askAbout(second, true); err != nil {
			t.Fatalf("asking about the next question once the first is closed: %v", err)
		}
		if err := askAbout(first, true); err != nil {
			t.Fatalf("asking about a closed question: %v", err)
		}
	}},
	{"a position the participant reached stays reachable in a sequential contest", func(t *testing.T, ctx context.Context, x Target) {
		contest := x.NewContest()
		ana, ben := x.NewParticipant(contest), x.NewParticipant(contest)
		staff, _ := x.NewStaff()
		first, second, third := x.NewQuestion(contest), x.NewQuestion(contest), x.NewQuestion(contest)
		x.Reach(ana.Registration, 2)

		askAbout := func(registration, question uuid.UUID) error {
			_, err := x.Repo.Ask(ctx, clarifications.Clarification{
				ContestID: contest, RegistrationID: registration, QuestionID: &question, Body: "Why?", CreatedAt: x.Now,
			}, 100, true)
			return err
		}
		for _, question := range []uuid.UUID{first, second} {
			if err := askAbout(ana.Registration, question); err != nil {
				t.Fatalf("asking about a question at or below the reached position: %v", err)
			}
		}
		if err := askAbout(ana.Registration, third); !errors.Is(err, clarifications.ErrQuestionNotFound) {
			t.Fatalf("asking about a question past the reached position = %v, want ErrQuestionNotFound", err)
		}
		if err := askAbout(ben.Registration, second); !errors.Is(err, clarifications.ErrQuestionNotFound) {
			t.Fatalf("another participant asking about ana's reached question = %v, want ErrQuestionNotFound", err)
		}

		// Ana never closed the first question, so only her reached position
		// makes the second one visible to her.
		x.Close(ben.Registration, first)
		asked := ask(t, ctx, x, contest, ben.Registration, &second, "about the second", x.Now.Add(time.Second))
		answer(t, ctx, x, contest, asked.ID, staff, clarifications.Public, x.Now.Add(2*time.Second))
		entries, err := x.Repo.Feed(ctx, contest, ana.Registration, latest, 10, true)
		if err != nil {
			t.Fatalf("Feed = %v", err)
		}
		for _, entry := range entries {
			if c := entry.Clarification; c != nil && c.ID == asked.ID {
				if c.QuestionID == nil || *c.QuestionID != second {
					t.Fatalf("ben's public answer names %v to a reader who reached it, want %v", c.QuestionID, second)
				}
				return
			}
		}
		t.Fatalf("ben's public answer is missing from ana's feed: %+v", entries)
	}},
	{"the open cap counts only the registration's unanswered questions", func(t *testing.T, ctx context.Context, x Target) {
		contest := x.NewContest()
		a, b := x.NewParticipant(contest), x.NewParticipant(contest)
		staff, _ := x.NewStaff()
		first := ask(t, ctx, x, contest, a.Registration, nil, "one", x.Now)
		ask(t, ctx, x, contest, a.Registration, nil, "two", x.Now.Add(time.Second))
		_, err := x.Repo.Ask(ctx, clarifications.Clarification{
			ContestID: contest, RegistrationID: a.Registration, Body: "three", CreatedAt: x.Now,
		}, 2, false)
		if !errors.Is(err, clarifications.ErrTooManyOpen) {
			t.Fatalf("a third open question at a cap of two = %v, want ErrTooManyOpen", err)
		}
		if open := openCount(t, ctx, x, a.Registration); open != 2 {
			t.Fatalf("OpenCount = %d after a refused ask, want 2", open)
		}
		// Another participant's questions are not counted against a.
		ask(t, ctx, x, contest, b.Registration, nil, "mine", x.Now)
		answer(t, ctx, x, contest, first.ID, staff, clarifications.Private, x.Now.Add(time.Minute))
		ask(t, ctx, x, contest, a.Registration, nil, "three", x.Now.Add(2*time.Minute))
		if open := openCount(t, ctx, x, a.Registration); open != 2 {
			t.Fatalf("OpenCount = %d after an answer freed a place, want 2", open)
		}
	}},
	{"the feed holds own questions, public answers and announcements, never another's private question", func(t *testing.T, ctx context.Context, x Target) {
		contest, other := x.NewContest(), x.NewContest()
		a, b, c := x.NewParticipant(contest), x.NewParticipant(contest), x.NewParticipant(contest)
		outsider := x.NewParticipant(other)
		staff, _ := x.NewStaff()

		mine := ask(t, ctx, x, contest, a.Registration, nil, "a asks", x.Now)
		privateB := ask(t, ctx, x, contest, b.Registration, nil, "b asks privately", x.Now.Add(time.Second))
		publicC := ask(t, ctx, x, contest, c.Registration, nil, "c asks for everyone", x.Now.Add(2*time.Second))
		waitingB := ask(t, ctx, x, contest, b.Registration, nil, "b waits", x.Now.Add(3*time.Second))
		answer(t, ctx, x, contest, privateB.ID, staff, clarifications.Private, x.Now.Add(4*time.Second))
		answer(t, ctx, x, contest, publicC.ID, staff, clarifications.Public, x.Now.Add(5*time.Second))
		elsewhere := ask(t, ctx, x, other, outsider.Registration, nil, "elsewhere", x.Now)
		answer(t, ctx, x, other, elsewhere.ID, staff, clarifications.Public, x.Now.Add(time.Second))
		note := announce(t, ctx, x, contest, staff, "Five more minutes", x.Now.Add(6*time.Second))
		announce(t, ctx, x, other, staff, "Not for this contest", x.Now.Add(6*time.Second))

		got := feedIDs(t, ctx, x, contest, a.Registration, latest, 50)
		want := []uuid.UUID{note.ID, publicC.ID, mine.ID}
		if !slices.Equal(got, want) {
			t.Fatalf("a's feed = %v, want the announcement, c's public answer and a's own question %v", got, want)
		}
		got = feedIDs(t, ctx, x, contest, b.Registration, latest, 50)
		want = []uuid.UUID{note.ID, publicC.ID, privateB.ID, waitingB.ID}
		if !slices.Equal(got, want) {
			t.Fatalf("b's feed = %v, want %v", got, want)
		}
	}},
	{"the feed names a public answer's question only when the reader can reach it", func(t *testing.T, ctx context.Context, x Target) {
		contest := x.NewContest()
		ana, ben := x.NewParticipant(contest), x.NewParticipant(contest)
		staff, _ := x.NewStaff()
		first, second := x.NewQuestion(contest), x.NewQuestion(contest)
		x.Close(ana.Registration, first)
		asked := ask(t, ctx, x, contest, ana.Registration, &second, "about the second", x.Now)
		answer(t, ctx, x, contest, asked.ID, staff, clarifications.Public, x.Now.Add(time.Second))

		named := func(reader uuid.UUID, sequential bool) *uuid.UUID {
			t.Helper()
			entries, err := x.Repo.Feed(ctx, contest, reader, latest, 10, sequential)
			if err != nil || len(entries) != 1 || entries[0].Clarification == nil {
				t.Fatalf("Feed = %+v, %v, want the one public answer", entries, err)
			}
			return entries[0].Clarification.QuestionID
		}
		if got := named(ben.Registration, true); got != nil {
			t.Fatalf("ben, who has not reached the second question, is told its id %v", got)
		}
		if got := named(ben.Registration, false); got == nil || *got != second {
			t.Fatalf("outside sequential order the question is %v, want %v", got, second)
		}
		if got := named(ana.Registration, true); got == nil || *got != second {
			t.Fatalf("the asker's own question names %v, want %v", got, second)
		}
		x.Close(ben.Registration, first)
		if got := named(ben.Registration, true); got == nil || *got != second {
			t.Fatalf("once ben reaches it the question is %v, want %v", got, second)
		}
	}},
	{"the feed pages newest posted first, strictly before the cursor", func(t *testing.T, ctx context.Context, x Target) {
		contest := x.NewContest()
		p := x.NewParticipant(contest)
		staff, _ := x.NewStaff()
		first := ask(t, ctx, x, contest, p.Registration, nil, "first", x.Now)
		second := ask(t, ctx, x, contest, p.Registration, nil, "second", x.Now.Add(time.Second))
		note := announce(t, ctx, x, contest, staff, "note", x.Now.Add(2*time.Second))
		// Answered last, so posted last: an answer brings its question up.
		answered := answer(t, ctx, x, contest, first.ID, staff, clarifications.Private, x.Now.Add(3*time.Second))

		page := feed(t, ctx, x, contest, p.Registration, latest, 2)
		if len(page) != 2 || page[0].Clarification == nil || page[0].Clarification.ID != first.ID ||
			page[1].Announcement == nil || page[1].Announcement.ID != note.ID {
			t.Fatalf("first page = %+v, want the answered question, then the announcement", page)
		}
		if a := page[0].Clarification.Answer; a == nil || !a.At.Equal(answered.Answer.At) {
			t.Fatalf("the feed's answer = %+v, want the one given", a)
		}
		after := clarifications.Cursor{At: page[1].Announcement.CreatedAt, ID: note.ID}
		rest := feedIDs(t, ctx, x, contest, p.Registration, after, 2)
		if !slices.Equal(rest, []uuid.UUID{second.ID}) {
			t.Fatalf("the page after the announcement = %v, want only %v", rest, second.ID)
		}
	}},
	{"the queue lists the open questions oldest first and the answered most recently answered first", func(t *testing.T, ctx context.Context, x Target) {
		contest, other := x.NewContest(), x.NewContest()
		a, b := x.NewParticipant(contest), x.NewParticipant(contest)
		outsider := x.NewParticipant(other)
		staff, staffLogin := x.NewStaff()
		older := ask(t, ctx, x, contest, b.Registration, nil, "older", x.Now)
		newer := ask(t, ctx, x, contest, a.Registration, nil, "newer", x.Now.Add(time.Second))
		third := ask(t, ctx, x, contest, a.Registration, nil, "third", x.Now.Add(2*time.Second))
		fourth := ask(t, ctx, x, contest, b.Registration, nil, "fourth", x.Now.Add(3*time.Second))
		ask(t, ctx, x, other, outsider.Registration, nil, "elsewhere", x.Now)
		answer(t, ctx, x, contest, fourth.ID, staff, clarifications.Private, x.Now.Add(time.Minute))
		answer(t, ctx, x, contest, third.ID, staff, clarifications.Public, x.Now.Add(2*time.Minute))

		open := queue(t, ctx, x, contest, clarifications.StateOpen, 50, uuid.Nil)
		if len(open) != 2 || open[0].ID != older.ID || open[1].ID != newer.ID {
			t.Fatalf("open queue = %+v, want %v then %v", open, older.ID, newer.ID)
		}
		if open[0].AskerLogin != b.Login || open[0].AskerFullName != b.FullName || open[0].Answer != nil {
			t.Fatalf("an open item = %+v, want b's login %q and name %q, unanswered", open[0], b.Login, b.FullName)
		}
		if paged := queue(t, ctx, x, contest, clarifications.StateOpen, 1, older.ID); len(paged) != 1 || paged[0].ID != newer.ID {
			t.Fatalf("open queue after %v, limit 1 = %+v, want %v", older.ID, paged, newer.ID)
		}
		done := queue(t, ctx, x, contest, clarifications.StateAnswered, 50, uuid.Nil)
		if len(done) != 2 || done[0].ID != third.ID || done[1].ID != fourth.ID {
			t.Fatalf("answered queue = %+v, want %v then %v", done, third.ID, fourth.ID)
		}
		if done[0].AnsweredByLogin != staffLogin || done[0].Answer == nil || done[0].Answer.Visibility != clarifications.Public {
			t.Fatalf("an answered item = %+v, want answered publicly by %q", done[0], staffLogin)
		}
		if paged := queue(t, ctx, x, contest, clarifications.StateAnswered, 1, third.ID); len(paged) != 1 || paged[0].ID != fourth.ID {
			t.Fatalf("answered queue after %v, limit 1 = %+v, want %v", third.ID, paged, fourth.ID)
		}
		counts, err := x.Repo.Counts(ctx, contest)
		if err != nil || counts != (clarifications.Counts{Open: 2, Answered: 2}) {
			t.Fatalf("Counts = %+v, %v, want two open and two answered", counts, err)
		}
	}},
	// The desk pages past the hundred it keeps live by naming the last item it
	// holds; an offset would repeat or skip items as answers move the lists.
	{"a queue page starts after the item it names, wherever that item has gone since", func(t *testing.T, ctx context.Context, x Target) {
		contest, other := x.NewContest(), x.NewContest()
		p := x.NewParticipant(contest)
		outsider := x.NewParticipant(other)
		staff, _ := x.NewStaff()
		first := ask(t, ctx, x, contest, p.Registration, nil, "first", x.Now)
		second := ask(t, ctx, x, contest, p.Registration, nil, "second", x.Now.Add(time.Second))
		third := ask(t, ctx, x, contest, p.Registration, nil, "third", x.Now.Add(2*time.Second))
		foreign := ask(t, ctx, x, other, outsider.Registration, nil, "elsewhere", x.Now)

		// The page the desk read ended at second; second is answered meanwhile.
		answer(t, ctx, x, contest, second.ID, staff, clarifications.Private, x.Now.Add(time.Minute))
		if rest := queue(t, ctx, x, contest, clarifications.StateOpen, 50, second.ID); len(rest) != 1 || rest[0].ID != third.ID {
			t.Fatalf("open queue after the answered %v = %+v, want only %v", second.ID, rest, third.ID)
		}
		if rest := queue(t, ctx, x, contest, clarifications.StateOpen, 50, first.ID); len(rest) != 1 || rest[0].ID != third.ID {
			t.Fatalf("open queue after %v = %+v, want only %v", first.ID, rest, third.ID)
		}
		for _, unknown := range []uuid.UUID{uuid.New(), foreign.ID} {
			if rest := queue(t, ctx, x, contest, clarifications.StateOpen, 50, unknown); len(rest) != 0 {
				t.Fatalf("open queue after %v, not this contest's = %+v, want nothing", unknown, rest)
			}
		}
	}},
	{"one clarification reads as staff see it, only in its own contest", func(t *testing.T, ctx context.Context, x Target) {
		contest, other := x.NewContest(), x.NewContest()
		p := x.NewParticipant(contest)
		staff, staffLogin := x.NewStaff()
		asked := ask(t, ctx, x, contest, p.Registration, nil, "q", x.Now)
		if _, err := x.Repo.Asked(ctx, other, asked.ID); !errors.Is(err, clarifications.ErrNotFound) {
			t.Fatalf("reading through another contest = %v, want ErrNotFound", err)
		}
		answer(t, ctx, x, contest, asked.ID, staff, clarifications.Private, x.Now.Add(time.Minute))
		got, err := x.Repo.Asked(ctx, contest, asked.ID)
		if err != nil || got.ID != asked.ID || got.AskerLogin != p.Login || got.AskerFullName != p.FullName ||
			got.AnsweredByLogin != staffLogin || got.Answer == nil {
			t.Fatalf("Asked = %+v, %v, want the answered question with %q as asker and %q as who answered", got, err, p.Login, staffLogin)
		}
	}},
	{"a question is answered once, only in its own contest", func(t *testing.T, ctx context.Context, x Target) {
		contest, other := x.NewContest(), x.NewContest()
		p := x.NewParticipant(contest)
		staff, _ := x.NewStaff()
		asked := ask(t, ctx, x, contest, p.Registration, nil, "q", x.Now)
		given := clarifications.Answer{Body: "No.", Declined: true, Visibility: clarifications.Public, By: &staff, At: x.Now.Add(time.Minute)}
		if _, err := x.Repo.Answer(ctx, other, asked.ID, given); !errors.Is(err, clarifications.ErrNotFound) {
			t.Fatalf("answering through another contest = %v, want ErrNotFound", err)
		}
		if _, err := x.Repo.Answer(ctx, contest, uuid.New(), given); !errors.Is(err, clarifications.ErrNotFound) {
			t.Fatalf("answering a clarification that does not exist = %v, want ErrNotFound", err)
		}
		answered, err := x.Repo.Answer(ctx, contest, asked.ID, given)
		if err != nil {
			t.Fatalf("Answer: %v", err)
		}
		got := answered.Answer
		if got == nil || got.Body != "No." || !got.Declined || got.Visibility != clarifications.Public ||
			got.By == nil || *got.By != staff || !got.At.Equal(given.At) || got.EditedAt != nil {
			t.Fatalf("the stored answer = %+v, want %+v", got, given)
		}
		if _, err := x.Repo.Answer(ctx, contest, asked.ID, given); !errors.Is(err, clarifications.ErrAlreadyAnswered) {
			t.Fatalf("answering twice = %v, want ErrAlreadyAnswered", err)
		}
	}},
	{"an edit replaces the answer, keeps who answered and when, and says what it replaced", func(t *testing.T, ctx context.Context, x Target) {
		contest, other := x.NewContest(), x.NewContest()
		p := x.NewParticipant(contest)
		staff, _ := x.NewStaff()
		editor, _ := x.NewStaff()
		asked := ask(t, ctx, x, contest, p.Registration, nil, "q", x.Now)
		replacement := clarifications.Answer{Body: "Yes.", Visibility: clarifications.Public, By: &editor, At: x.Now.Add(time.Hour)}
		if _, _, err := x.Repo.EditAnswer(ctx, contest, asked.ID, replacement); !errors.Is(err, clarifications.ErrNotAnswered) {
			t.Fatalf("editing before an answer = %v, want ErrNotAnswered", err)
		}
		first := answer(t, ctx, x, contest, asked.ID, staff, clarifications.Private, x.Now.Add(time.Minute))
		if _, _, err := x.Repo.EditAnswer(ctx, other, asked.ID, replacement); !errors.Is(err, clarifications.ErrNotFound) {
			t.Fatalf("editing through another contest = %v, want ErrNotFound", err)
		}
		before, after, err := x.Repo.EditAnswer(ctx, contest, asked.ID, replacement)
		if err != nil {
			t.Fatalf("EditAnswer: %v", err)
		}
		if before.Answer == nil || before.Answer.Body != first.Answer.Body || before.Answer.Visibility != clarifications.Private {
			t.Fatalf("before = %+v, want the first answer", before.Answer)
		}
		got := after.Answer
		if got == nil || got.Body != "Yes." || got.Declined || got.Visibility != clarifications.Public ||
			got.By == nil || *got.By != staff || !got.At.Equal(first.Answer.At) ||
			got.EditedAt == nil || !got.EditedAt.Equal(replacement.At) {
			t.Fatalf("after = %+v, want the new text and visibility, the first author and time, edited at %v", got, replacement.At)
		}
	}},
	{"announcements page newest first with their total", func(t *testing.T, ctx context.Context, x Target) {
		contest, other := x.NewContest(), x.NewContest()
		staff, _ := x.NewStaff()
		first := announce(t, ctx, x, contest, staff, "first", x.Now)
		second := announce(t, ctx, x, contest, staff, "second", x.Now.Add(time.Second))
		announce(t, ctx, x, other, staff, "elsewhere", x.Now)
		if first.ID == uuid.Nil || first.Body != "first" || first.Author == nil || *first.Author != staff || !first.CreatedAt.Equal(x.Now) {
			t.Fatalf("Announce returned %+v", first)
		}
		items, total, err := x.Repo.Announcements(ctx, contest, 1, 0)
		if err != nil || total != 2 || len(items) != 1 || items[0].ID != second.ID {
			t.Fatalf("Announcements(limit 1) = %+v, %d, %v, want the second of two", items, total, err)
		}
		items, _, err = x.Repo.Announcements(ctx, contest, 1, 1)
		if err != nil || len(items) != 1 || items[0].ID != first.ID {
			t.Fatalf("Announcements(offset 1) = %+v, %v, want the first", items, err)
		}
	}},
}

var latest = clarifications.Cursor{At: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), ID: uuid.Max}

func ask(t *testing.T, ctx context.Context, x Target, contest, registration uuid.UUID, question *uuid.UUID, body string, at time.Time) clarifications.Clarification {
	t.Helper()
	asked, err := x.Repo.Ask(ctx, clarifications.Clarification{
		ContestID: contest, RegistrationID: registration, QuestionID: question, Body: body, CreatedAt: at,
	}, clarifications.MaxOpenPerRegistration, false)
	if err != nil {
		t.Fatalf("Ask(%q): %v", body, err)
	}
	return asked
}

func answer(t *testing.T, ctx context.Context, x Target, contest, id, staff uuid.UUID, visibility clarifications.Visibility, at time.Time) clarifications.Clarification {
	t.Helper()
	answered, err := x.Repo.Answer(ctx, contest, id, clarifications.Answer{
		Body: "Answer.", Visibility: visibility, By: &staff, At: at,
	})
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	return answered
}

func announce(t *testing.T, ctx context.Context, x Target, contest, staff uuid.UUID, body string, at time.Time) clarifications.Announcement {
	t.Helper()
	posted, err := x.Repo.Announce(ctx, clarifications.Announcement{ContestID: contest, Body: body, Author: &staff, CreatedAt: at})
	if err != nil {
		t.Fatalf("Announce: %v", err)
	}
	return posted
}

func openCount(t *testing.T, ctx context.Context, x Target, registration uuid.UUID) int {
	t.Helper()
	open, err := x.Repo.OpenCount(ctx, registration)
	if err != nil {
		t.Fatalf("OpenCount: %v", err)
	}
	return open
}

func feed(t *testing.T, ctx context.Context, x Target, contest, registration uuid.UUID, before clarifications.Cursor, limit int) []clarifications.Entry {
	t.Helper()
	entries, err := x.Repo.Feed(ctx, contest, registration, before, limit, false)
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	return entries
}

func feedIDs(t *testing.T, ctx context.Context, x Target, contest, registration uuid.UUID, before clarifications.Cursor, limit int) []uuid.UUID {
	t.Helper()
	var ids []uuid.UUID
	for _, e := range feed(t, ctx, x, contest, registration, before, limit) {
		if e.Announcement != nil {
			ids = append(ids, e.Announcement.ID)
		} else {
			ids = append(ids, e.Clarification.ID)
		}
	}
	return ids
}

func queue(t *testing.T, ctx context.Context, x Target, contest uuid.UUID, state clarifications.State, limit int, after uuid.UUID) []clarifications.Asked {
	t.Helper()
	items, err := x.Repo.Queue(ctx, contest, state, limit, after)
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	return items
}
