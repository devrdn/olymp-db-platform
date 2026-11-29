package contests

import (
	"container/list"
	"crypto/sha256"
	"encoding/binary"
	"regexp/syntax"
	"strings"
	"sync"
	"sync/atomic"
)

// Bounds on answerTests (CLAUDE.md rule 2). A list's weight is an upper
// estimate of the heap its patterns keep once compiled (programWeight); an
// answer that is no pattern weighs little and is bounded by the count. A
// count alone would not bound the cache: one pattern the bounds accept kept
// up to 1.7 MB, and the heaviest list of fifty, \P{Cn} repeated 96 times,
// keeps 80 MiB at a weight of 127 MiB, just under the half of the cache a
// list may weigh and still be kept.
const (
	maxCachedAnswerLists  = 1024
	maxCachedAnswerWeight = 256 << 20
)

// answerTests is the process's cache of compiled answer lists, shared by an
// answer being graded, a rejudge and the options a choice question counts as
// correct. Compiling a pattern costs up to maxAnswerPatternCompile, and more
// for one stored before that bound, where matching a short value against it
// costs microseconds; an answer would otherwise pay it for every pattern of
// its question, under its registration's lock. With the cache a list is
// compiled once per process, by whoever grades by it first; Submit does so
// before it takes the lock. It is keyed by the answers' content, so a
// corrected list is another key and nothing is invalidated; the least
// recently used list goes first.
var answerTests = newAnswerTestCache(
	maxCachedAnswerLists, maxCachedAnswerWeight)

// answerTestCache is answerTests' type, safe for concurrent use.
type answerTestCache struct {
	maxLists, maxWeight int

	mu    sync.Mutex
	held  int        // the weight of the lists kept
	order *list.List // of *compiledAnswers, the most recently used first
	byKey map[[sha256.Size]byte]*list.Element

	// compiled counts the lists compiled, kept or not.
	compiled atomic.Int64
}

// compiledAnswers is one answer list compiled; get fills it once.
type compiledAnswers struct {
	key  [sha256.Size]byte
	once sync.Once
	test func(value string) bool
	// broken holds the indexes of the answers whose pattern did not compile.
	broken []int
	// weight is what the list adds to the cache's held, written under its
	// mutex once the list is compiled and kept.
	weight int
}

func newAnswerTestCache(maxLists, maxWeight int) *answerTestCache {
	return &answerTestCache{
		maxLists: maxLists, maxWeight: maxWeight,
		order: list.New(), byKey: map[[sha256.Size]byte]*list.Element{},
	}
}

// get returns answers compiled, from the cache or compiled now. The compile
// runs outside the cache's mutex and once per entry: callers missing the same
// list at once wait for the first instead of each compiling it.
func (c *answerTestCache) get(answers []Answer) *compiledAnswers {
	key := answersKey(answers)
	c.mu.Lock()
	e, ok := c.byKey[key]
	if ok {
		c.order.MoveToFront(e)
	} else {
		e = c.order.PushFront(&compiledAnswers{key: key})
		c.byKey[key] = e
		c.evict()
	}
	c.mu.Unlock()

	entry := e.Value.(*compiledAnswers)
	entry.once.Do(func() {
		weight := entry.compile(answers)
		c.compiled.Add(1)
		c.weigh(e, weight)
	})
	return entry
}

// weigh counts a compiled entry's weight and evicts for it. A list heavier
// than half the cache is dropped instead, compiled for the calls that waited
// on it and again for the next: two such lists would evict each other on
// every alternate answer, and the cache would hold their weight for nothing.
// Each such compile costs at most maxAnswers times maxAnswerPatternCompile,
// 0.1 s, for patterns saved under that bound.
func (c *answerTestCache) weigh(e *list.Element, weight int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := e.Value.(*compiledAnswers)
	if c.byKey[entry.key] != e {
		return
	}
	if weight > c.maxWeight/2 {
		c.order.Remove(e)
		delete(c.byKey, entry.key)
		return
	}
	entry.weight = weight
	c.held += weight
	c.evict()
}

// evict drops the least recently used lists until the cache is within its
// bounds. The caller holds the mutex.
func (c *answerTestCache) evict() {
	for c.order.Len() > c.maxLists || c.held > c.maxWeight {
		oldest := c.order.Remove(c.order.Back()).(*compiledAnswers)
		delete(c.byKey, oldest.key)
		c.held -= oldest.weight
	}
}

// answersKey identifies an answer list by the match kind and value of each
// answer, in order, each length-prefixed so no two lists share a key. Only the
// digest is kept, never a value.
func answersKey(answers []Answer) [sha256.Size]byte {
	h := sha256.New()
	var n [binary.MaxVarintLen64]byte
	for _, a := range answers {
		for _, field := range []string{a.MatchKind, a.Value} {
			h.Write(n[:binary.PutUvarint(n[:], uint64(len(field)))])
			h.Write([]byte(field))
		}
	}
	var key [sha256.Size]byte
	h.Sum(key[:0])
	return key
}

// compile builds each answer's matcher once, and the test of a value against
// all of them, and returns the list's weight.
func (c *compiledAnswers) compile(answers []Answer) (weight int) {
	weight = listWeight
	matchers := make([]func(string) bool, 0, len(answers))
	for i, a := range answers {
		matches, prog, err := answerMatcher(a)
		if err != nil {
			c.broken = append(c.broken, i)
			continue
		}
		matchers = append(matchers, matches)
		weight += answerWeight + len(a.Value) + programWeight(prog)
	}
	c.test = func(value string) bool {
		for _, matches := range matchers {
			if matches(value) {
				return true
			}
		}
		return false
	}
	return weight
}

// answerMatcher is one reference answer as a test of a value, by its
// match_kind (§6), with its pattern compiled once; prog is that pattern's
// program, nil for an answer that is no pattern.
//
// A pattern is anchored to the whole answer (compileAnswerPattern), so it is
// matched against the value with only the ends trimmed; otherwise a stray
// space or pasted newline would decide right and wrong. Go's regexp is RE2,
// linear in the value, which maxAnswerRunes bounds, but by a factor the
// pattern sets, which maxAnswerPatternInsts bounds when a pattern is saved:
// one stored before that bound can cost milliseconds a value. One answer
// being submitted pays that once, under its rate limit; a rejudge, which
// matches every stored answer, bounds its grading by time.
func answerMatcher(a Answer) (matches func(string) bool, prog *syntax.Prog, err error) {
	switch a.MatchKind {
	case MatchExact:
		return func(value string) bool { return value == a.Value }, nil, nil
	case MatchExactCI:
		return func(value string) bool { return strings.EqualFold(value, a.Value) }, nil, nil
	case MatchRegex:
		re, prog, err := compileAnswerPattern(a.Value, 0)
		if err != nil {
			return nil, nil, err
		}
		return func(value string) bool { return re.MatchString(strings.TrimSpace(value)) }, prog, nil
	default:
		// Answer.Validate refuses any other kind; treating an unknown one as
		// a match would score a row nobody validated.
		return func(string) bool { return false }, nil, nil
	}
}

// What a compiled answer list weighs in answerTests. For a pattern it is an
// upper estimate of what package regexp keeps: the program, and for a pattern
// it can match in one pass a copy in which every instruction holds the runes
// it dispatches on. An instruction that matches a rune holds its own; any
// other holds those of the rune instructions it leads to without matching
// one, at most the pattern's distinct classes together. On go1.26 it came to
// 1.2 to 2.3 times the heap measured for patterns package regexp matches in
// one pass, the least for a long run of one case-folded letter, and to a
// hundred times the heap of one it does not, which has no copy.
const (
	listWeight    = 256
	answerWeight  = 64
	patternWeight = 8 << 10
	instWeight    = 128
	// A rune of a class, in the program's own slice.
	classRuneWeight = 5
	// A rune an instruction of the one-pass copy holds, with its share of
	// the instruction's dispatch table and of the slack its slice grew by.
	onePassRuneWeight = 12
	// The runes the copy holds for a single case-folded letter or a dot.
	onePassRunesAtLeast = 8
	// How many instructions are followed from one before it is charged the
	// most it could hold, which keeps the estimate linear in the program.
	maxInstsFollowed = 256
)

// programWeight estimates the heap package regexp keeps for a pattern whose
// program is prog; nil, an answer that is no pattern, weighs nothing.
func programWeight(prog *syntax.Prog) int {
	if prog == nil {
		return 0
	}
	var (
		slices   = map[*rune]bool{}
		contents = map[[sha256.Size]byte]bool{}
		kept     int // the capacity of the program's distinct class slices
		union    int // the runes of its distinct classes
		held     int // the runes its instructions hold in the one-pass copy
	)
	for _, inst := range prog.Inst {
		if len(inst.Rune) == 0 || slices[&inst.Rune[0]] {
			continue
		}
		slices[&inst.Rune[0]] = true
		kept += cap(inst.Rune)
		content := make([]byte, 0, 4*len(inst.Rune))
		for _, r := range inst.Rune {
			content = binary.LittleEndian.AppendUint32(content, uint32(r)) // #nosec G115 -- a rune in a compiled program is a code point, 0..0x10FFFF
		}
		if key := sha256.Sum256(content); !contents[key] {
			contents[key] = true
			union += len(inst.Rune) + onePassRunesAtLeast
		}
	}
	follow := instsFollower{prog: prog, most: union, seen: make([]int, len(prog.Inst))}
	for pc := range prog.Inst {
		held += follow.runesHeldBy(pc)
	}
	return patternWeight + instWeight*len(prog.Inst) + classRuneWeight*kept + onePassRuneWeight*held
}

// instsFollower walks a program from one instruction to the rune instructions
// it leads to without matching a rune.
type instsFollower struct {
	prog *syntax.Prog
	most int
	// seen marks the instructions the walk numbered walk has visited.
	seen []int
	walk int
}

// runesHeldBy is an upper bound on the runes the instruction at pc holds in
// the one-pass copy, at most f.most.
func (f *instsFollower) runesHeldBy(pc int) int {
	f.walk++
	var (
		runes, followed int
		pending         = []uint32{uint32(pc)} // #nosec G115 -- pc is below len(prog.Inst), which the program bounds far under 2^32
	)
	for len(pending) > 0 {
		at := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if f.seen[at] == f.walk {
			continue
		}
		f.seen[at] = f.walk
		inst := &f.prog.Inst[at]
		switch inst.Op {
		case syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
			runes += len(inst.Rune) + onePassRunesAtLeast
		case syntax.InstAlt, syntax.InstAltMatch:
			pending = append(pending, inst.Out, inst.Arg)
		case syntax.InstCapture, syntax.InstEmptyWidth, syntax.InstNop:
			pending = append(pending, inst.Out)
		}
		if followed++; runes >= f.most || followed > maxInstsFollowed {
			return f.most
		}
	}
	return runes
}
