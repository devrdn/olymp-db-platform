package api

import (
	"fmt"
	"sync"

	"github.com/google/uuid"
)

// Bounds on how many long requests run at once, for routes that hold a pooled
// connection or a core for seconds: a rate budget bounds a minute, not an
// instant. A request finding its slot taken is refused at once, never parked
// to wait: a slot can be held for a long time, and a request waiting that long
// is worse than one told to come back. In-process only: each replica keeps its
// own count, a weaker bound but never a broken one, and the pool it protects
// is per process too.

// Slots counts the requests of one kind running on this instance, up to a
// fixed number.
type Slots struct {
	mu   sync.Mutex
	max  int
	open int
}

// NewSlots allows max requests at once; max must be at least one.
func NewSlots(max int) *Slots {
	if max < 1 {
		panic(fmt.Sprintf("api: %d slots could never admit anything", max))
	}
	return &Slots{max: max}
}

// enter claims one slot and returns its release; free is false when all are
// taken. release is never nil and safe to call more than once: a request can
// end on several paths, and returning a slot twice would hand out an extra one.
func (s *Slots) enter() (release func(), free bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open >= s.max {
		return func() {}, false
	}
	s.open++

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.open--
		})
	}, true
}

// SlotPerKey holds one slot per key, so a second request for a key already
// running is refused: "not the same thing twice". The zero value holds none.
type SlotPerKey struct {
	mu      sync.Mutex
	holders map[uuid.UUID]struct{}
}

// NewSlotPerKey returns slots holding no key, to share between handlers.
func NewSlotPerKey() *SlotPerKey { return &SlotPerKey{} }

// enter claims key's slot and returns its release; free is false when a
// request for key is already running. release is never nil and safe to call
// more than once, which never frees a later request's slot.
func (s *SlotPerKey) enter(key uuid.UUID) (release func(), free bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.holders[key]; busy {
		return func() {}, false
	}
	if s.holders == nil {
		s.holders = map[uuid.UUID]struct{}{}
	}
	s.holders[key] = struct{}{}

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			delete(s.holders, key)
		})
	}, true
}
