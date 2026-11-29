package contests

import (
	"context"

	"github.com/google/uuid"
)

// SequentialGate answers which questions a registration may open in a
// sequential contest (§6.1.1): a question is open when every question ordered
// before it is closed (answered correctly or run out of attempts on), or when
// the registration reached it earlier and a rejudge has since reopened an
// earlier one. Hidden questions count: the order is questions.ord.
//
// A plain read ahead of the write is safe here, unlike the deadline and
// attempt checks Insert folds in: while answers are taken, content cannot be
// edited (Contest.ContentEditable), so the state only grows more open.
type SequentialGate interface {
	// OpenThroughOf returns, for each registration ids names, the highest
	// position open to it: the larger of the lowest unclosed question's
	// position and the highest the registration reached, or math.MaxInt once
	// every question is closed. Every question at or below it is open, so a
	// list needs one statement rather than one per question, and so do
	// several registrations. An id that names no registration reads as one
	// that answered nothing.
	OpenThroughOf(ctx context.Context, contestID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int, error)
}

// questionOpen reports whether the question at position ord is open for
// registrationID: at or below its OpenThroughOf. The first question always
// is.
func questionOpen(ctx context.Context, gate SequentialGate, contestID, registrationID uuid.UUID, ord int) (bool, error) {
	through, err := gate.OpenThroughOf(ctx, contestID, []uuid.UUID{registrationID})
	if err != nil {
		return false, err
	}
	return ord <= through[registrationID], nil
}
