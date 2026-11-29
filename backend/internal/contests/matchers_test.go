package contests

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// AnswerListsCompiled is how many answer lists the process's cache has
// compiled, for the external tests of the paths that grade through it.
func AnswerListsCompiled() int64 { return answerTests.compiled.Load() }

func (c *answerTestCache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}

func (c *answerTestCache) weight() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.held
}

func regexAnswers(values ...string) []Answer {
	answers := make([]Answer, 0, len(values))
	for _, v := range values {
		answers = append(answers, Answer{MatchKind: MatchRegex, Value: v})
	}
	return answers
}

func TestAnAnswerListIsCompiledOncePerContent(t *testing.T) {
	cache := newAnswerTestCache(10, 1<<30)
	list := regexAnswers("(the )?butler", "gardener")

	first := cache.get(list)
	second := cache.get(regexAnswers("(the )?butler", "gardener"))

	if got := cache.compiled.Load(); got != 1 {
		t.Fatalf("compiled %d lists for the same content twice, want 1", got)
	}
	if !first.test("the butler") || !second.test("gardener") || second.test("cook") {
		t.Error("the cached test does not grade as the answers do")
	}
	changed := cache.get(regexAnswers("(the )?butler", "cook"))
	if got := cache.compiled.Load(); got != 2 || !changed.test("cook") {
		t.Errorf("compiled %d lists after a change, want 2, the changed one grading by its own answers", got)
	}
	// The match kind is part of the content.
	cache.get([]Answer{{MatchKind: MatchExact, Value: "(the )?butler"}, {MatchKind: MatchRegex, Value: "cook"}})
	if got := cache.compiled.Load(); got != 3 {
		t.Errorf("compiled %d lists after a change of match kind, want 3", got)
	}
}

func TestTheCacheHoldsAtMostItsEntriesAndEvictsTheLeastRecentlyUsed(t *testing.T) {
	cache := newAnswerTestCache(3, 1<<30)
	lists := make([][]Answer, 5)
	for i := range lists {
		lists[i] = regexAnswers(fmt.Sprintf("answer-%d", i))
	}
	cache.get(lists[0])
	cache.get(lists[1])
	cache.get(lists[2])
	cache.get(lists[0]) // now the most recent
	cache.get(lists[3]) // evicts lists[1]

	if n := cache.len(); n != 3 {
		t.Fatalf("holds %d lists, want 3", n)
	}
	before := cache.compiled.Load()
	cache.get(lists[0])
	cache.get(lists[2])
	if cache.compiled.Load() != before {
		t.Error("a recently used list was evicted")
	}
	cache.get(lists[1])
	if cache.compiled.Load() != before+1 {
		t.Error("the least recently used list was kept")
	}
}

func TestTheCacheHoldsAtMostItsWeight(t *testing.T) {
	nth := func(i int) []Answer { return regexAnswers(fmt.Sprintf(`\pL+|%d`, i)) }
	one := newAnswerTestCache(1, 1<<30).get(nth(0)).weight
	cache := newAnswerTestCache(100, 3*one)

	for i := range 6 {
		cache.get(nth(i))
		if w := cache.weight(); w > 3*one {
			t.Fatalf("weighs %d after %d lists, want at most %d", w, i+1, 3*one)
		}
	}
	if n := cache.len(); n != 3 {
		t.Errorf("holds %d lists of a third of its weight each, want 3", n)
	}
}

// Two lists that heavy would evict each other on every alternate answer.
func TestAListHeavierThanHalfTheCacheIsCompiledForItsCallAndNotKept(t *testing.T) {
	heavy := regexAnswers(`[\pL\pN]+`, `[\pL\pN\pM]+`, `[\pL\pN\pS]+`)
	weight := newAnswerTestCache(1, 1<<30).get(heavy).weight

	half := newAnswerTestCache(100, 2*weight)
	half.get(heavy)
	half.get(heavy)
	if half.len() != 1 || half.compiled.Load() != 1 {
		t.Errorf("holds %d lists, compiled %d: want a list of half the bound kept", half.len(), half.compiled.Load())
	}

	over := newAnswerTestCache(100, 2*weight-1)
	first := over.get(heavy)
	over.get(heavy)
	if over.len() != 0 || over.weight() != 0 || over.compiled.Load() != 2 {
		t.Errorf("holds %d lists weighing %d, compiled %d: want a list over half the bound never kept",
			over.len(), over.weight(), over.compiled.Load())
	}
	if !first.test("x1") {
		t.Error("a list not kept does not grade")
	}
}

// Everyone answering a question first waits for one compile of its list.
func TestConcurrentMissesOfOneListCompileItOnce(t *testing.T) {
	cache := newAnswerTestCache(8, 1<<30)
	var list []Answer
	for i := range 50 {
		list = append(list, Answer{MatchKind: MatchRegex, Value: fmt.Sprintf(`\pL{1,20}|%d`, i)})
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if !cache.get(list).test("49") {
				t.Error("the list does not grade by its answers")
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := cache.compiled.Load(); got != 1 {
		t.Errorf("16 concurrent misses compiled the list %d times, want 1", got)
	}
}

// retainedHeap is the heap one compiled copy of answers keeps, each pattern
// having matched once: the mean over copies, between two collections. A
// first copy is compiled, matched and dropped before the measure, so that
// what a match leaves in package regexp's pools is not counted as the list's.
func retainedHeap(answers []Answer, copies int) int {
	compiled := func() *compiledAnswers {
		c := &compiledAnswers{}
		c.compile(answers)
		c.test("no reference answer is this")
		return c
	}
	compiled()
	kept := make([]*compiledAnswers, copies)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range kept {
		kept[i] = compiled()
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(kept)
	return (int(after.HeapAlloc) - int(before.HeapAlloc)) / copies
}

// The cache's bound is on a weight, so the weight must not fall below the
// heap a list really keeps, and keeps a tenth above it so that a Go whose
// one-pass copy grows a little more still fails here first. It models what
// package regexp retains, a program and the one-pass copy with every
// instruction's runes; this holds it to the heap measured for the shapes
// listed, and cannot see a Go that keeps more for a shape outside them.
// Sequential: it reads the whole process's heap.
func TestAListsWeightIsAtLeastTheHeapItKeeps(t *testing.T) {
	const margin = 1.1
	short := func(weight, heap int) bool { return float64(weight) < margin*float64(heap) }
	wideFold := `(?i)[B-\x{10FFFF}]x`
	for _, pattern := range []string{
		"(the )?butler",
		`(?i)(select|выбрать)\s+\*\s+from\s+[a-z_][a-z0-9_]*(\s*;)?`,
		`(?i)[\p{L}\p{N}_ -]+`,
		`\pL{94}`, `\P{Cn}{0,48}`, `\pL{1,20}`, `(?:\pL|\pN){24}`, `(?:\pL{0,6}\pN){7}`,
		strings.Repeat(`[\p{Cn}\pL]`, 90), strings.Repeat(`\P{Cn}`, 97), strings.Repeat(`\p{Assigned}`, 80),
		// A capture holds a copy of what the instruction after it holds.
		`(\pL)(\pN)(\p{Ll})(\p{Lu})(\p{Lo})(\p{Mn})(\pM)(\pS)(\pP)(\p{Han})(\p{Greek})(\p{Nd})`,
		`(?:(\pL)|(\pN)|(\pM)|(\pS)|(\pP))+`, `(?:(\p{Lu})?(\p{Ll})?(\p{Lo})?(\pN)?(\pM)?)x`,
		// Each class keeps the capacity its folding grew to, for two runes.
		strings.Repeat(wideFold, 8),
		// One-pass copies of a long run of one folded letter come closest to
		// their weight.
		`(?i:k){1,46}\p{N}`, `(?i:k){1,46}(?i:\pN)`, `x{1,42}\pN`,
	} {
		answers := regexAnswers(pattern)
		weight := newAnswerTestCache(1, 1<<30).get(answers).weight

		// A light pattern is measured over enough copies to rise above what
		// else the process allocates meanwhile, some ten kilobytes.
		copies := 3
		if weight < 32<<10 {
			copies = 256
		}
		heap := retainedHeap(answers, copies)
		t.Logf("%.40q weighs %d, keeps %d (%.2f)", pattern, weight, heap, float64(weight)/float64(heap))
		if short(weight, heap) {
			t.Errorf("%.40q weighs %d and keeps %d bytes of heap, want the weight at least %.1f times that",
				pattern, weight, heap, margin)
		}
	}
	fifty := make([]Answer, 50)
	for i := range fifty {
		fifty[i] = Answer{MatchKind: MatchRegex, Value: fmt.Sprintf(`\pL{1,20}|%d`, i)}
	}
	weight := newAnswerTestCache(1, 1<<30).get(fifty).weight
	heap := retainedHeap(fifty, 2)
	t.Logf("fifty patterns weigh %d, keep %d (%.2f)", weight, heap, float64(weight)/float64(heap))
	if short(weight, heap) {
		t.Errorf("fifty patterns weigh %d and keep %d bytes of heap, want the weight at least %.1f times that",
			weight, heap, margin)
	}
}

func TestTheCacheIsSafeForConcurrentUse(t *testing.T) {
	cache := newAnswerTestCache(8, 1<<30)
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 200 {
				list := regexAnswers(fmt.Sprintf("answer-%d", (g+i)%20))
				if !cache.get(list).test(list[0].Value) {
					t.Errorf("%q does not match itself", list[0].Value)
					return
				}
			}
		}()
	}
	wg.Wait()
	if n := cache.len(); n > 8 {
		t.Errorf("holds %d lists, want at most 8", n)
	}
}

// A capture holds a copy of the one class after it, not of every class of the
// pattern: charged the latter, fifty answers of two dozen captured classes
// weighed 330 MiB for 13 MB of heap and were never kept.
func TestAListOfCapturedClassesIsLightEnoughToKeep(t *testing.T) {
	captured := `(?i:[a-\x{8fff}])` + strings.Repeat(`(\pL)(\pN)(\p{Ll})(\p{Lu})(\p{Lo})(\p{Mn})`, 4)
	list := make([]Answer, 50)
	for i := range list {
		list[i] = Answer{MatchKind: MatchRegex, Value: fmt.Sprintf("%s(%d)", captured, i)}
	}
	cache := newAnswerTestCache(maxCachedAnswerLists, maxCachedAnswerWeight)

	cache.get(list)

	if cache.len() != 1 {
		t.Errorf("a list weighing %d MiB is not kept", newAnswerTestCache(1, 1<<40).get(list).weight>>20)
	}
}

// The heaviest list the instruction bound lets through, fifty copies of the
// class that holds the most runes, is still kept: a weight raised to keep its
// margin over the heap must not push it past half the cache.
func TestTheHeaviestListTheBoundsAcceptIsKept(t *testing.T) {
	heaviest := strings.Repeat(`\P{Cn}`, 96)
	if _, _, err := compileAnswerPattern(heaviest, maxAnswerPatternInsts); err != nil {
		t.Fatalf("compileAnswerPattern() = %v, want the pattern within the instruction bound", err)
	}
	list := make([]Answer, maxAnswers)
	for i := range list {
		list[i] = Answer{MatchKind: MatchRegex, Value: heaviest}
	}
	cache := newAnswerTestCache(maxCachedAnswerLists, maxCachedAnswerWeight)

	cache.get(list)

	if cache.len() != 1 {
		t.Errorf("a list weighing %d MiB is not kept", newAnswerTestCache(1, 1<<40).get(list).weight>>20)
	}
}
