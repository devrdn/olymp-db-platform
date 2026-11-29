package contests

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"time"
)

// maxAnswerPatternInsts bounds the program a regex reference answer compiles
// to, which is what matching one value against it costs. At this size a
// maxAnswerRunes-long value took at most 1.75 ms on an Apple M1 Pro, for
// \p{Cn}*\p{Cn}{94} and classes mixing categories against 1000 four-byte
// runes: past 262144/insts bytes of value, package regexp leaves its
// backtracker for the slower NFA. The worst found on ASCII was 0.6 ms;
// (a{0,30}){0,30}b, at 1895 instructions, takes 4.3 ms. It is checked when
// answers are saved. A pattern stored before it is still graded, inside the
// rejudge's grading deadline, and is refused the next time its question's
// answers are saved, changed or not.
const maxAnswerPatternInsts = 100

// maxAnswerPatternCompile bounds what compiling a regex reference answer
// costs, which whoever first grades by its question's answers in a process
// pays for every pattern of the list (answerTests). A pattern within the
// instruction bound is refused when answerPatternCompileRuns compiles in a
// row each take longer, so one stalled goroutine refuses nothing, or at once
// when one takes longer than hopelessAnswerPatternCompile.
//
// Time is the measure because nothing in the compiled program follows the
// cost. It is the parser's: a case-folded range is walked rune by rune and
// the result merged away, so one class naming B-\x{10FFFF} 330 times under
// (?i) took 1.6 s to compile and left five instructions holding two runes. A
// rejudge bounds its grading by time for the same reason. The refusal
// therefore depends on the machine. On an Apple M1 Pro the patterns an
// organiser would write compiled in 12 to 540 µs, \P{Cn}{0,48} and
// (?:\pL{0,6}\pN){7} the slowest; the cheapest refused were case-folded
// ranges over tens of thousands of runes, (?i)[a-\x{ffff}] at 2.9 ms, which
// compile in microseconds without (?i).
//
// It depends on the machine's load as well, only ever towards refusing: with
// every core saturated those two slowest patterns were refused in up to a
// tenth of their saves, and the same save passed when sent again. A pattern
// that compiles close to the limit is accepted by some saves and refused by
// others on an idle machine too. Every save times every pattern of the list,
// stored ones included, so such a pattern can refuse a later correction of
// its question, during the contest as well, until it is simplified.
//
// Only a pattern being saved is timed; one stored before this bound is still
// compiled and graded, and is refused the next time its answers are saved.
const (
	maxAnswerPatternCompile  = 2 * time.Millisecond
	answerPatternCompileRuns = 3
	// A compile this slow is refused without another run: no stall explains
	// fifty times the limit, and two more runs would triple what refusing
	// the slowest pattern costs, 1.6 s.
	hopelessAnswerPatternCompile = 50 * maxAnswerPatternCompile
)

// compileAnswerPattern compiles a regex reference answer anchored to the
// whole answer, and returns beside it the program package regexp runs for it,
// which is what its size and its weight in the cache are read from. Matched
// as a substring, one answer listing every candidate would grade correct.
// Every caller compiles through here.
//
// The bare pattern is parsed and the anchors set around its tree: text like
// "a)|(b" would otherwise compile inside the group while escaping it, leaving
// part unanchored. Inline flags stay scoped to the group.
//
// A positive maxInsts refuses, with ErrAnswerPatternTooComplex, a program
// longer than that; one the parse already shows too long is refused before
// Simplify expands its repetitions, which for a pattern a thousand times past
// the bound costs hundreds of megabytes. Zero compiles a pattern of any size,
// for one stored before the bound.
func compileAnswerPattern(
	pattern string, maxInsts int,
) (*regexp.Regexp, *syntax.Prog, error) {
	bare, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil, nil, err
	}
	anchored := &syntax.Regexp{Op: syntax.OpConcat, Sub: []*syntax.Regexp{
		{Op: syntax.OpBeginText}, bare, {Op: syntax.OpEndText},
	}}
	tooLong := fmt.Errorf("%w: it compiles to more than %d instructions",
		ErrAnswerPatternTooComplex, maxInsts)
	if maxInsts > 0 && instsAtLeast(anchored, maxInsts) > maxInsts {
		return nil, nil, tooLong
	}
	prog, err := syntax.Compile(anchored.Simplify())
	if err != nil {
		return nil, nil, err
	}
	if maxInsts > 0 && len(prog.Inst) > maxInsts {
		return nil, nil, tooLong
	}
	re, err := regexp.Compile(anchoredAnswerPattern(pattern))
	return re, prog, err
}

// anchoredAnswerPattern is the text package regexp compiles for a pattern.
func anchoredAnswerPattern(pattern string) string {
	return `^(?:` + pattern + `)$`
}

// checkAnswerPatternCost refuses, with ErrAnswerPatternTooComplex, a pattern
// whose program is longer than maxAnswerPatternInsts or which takes longer
// than maxAnswerPatternCompile to compile on each of answerPatternCompileRuns
// runs, or than hopelessAnswerPatternCompile on one; a pattern that does not
// compile is ErrInvalidAnswer. now is the clock the compile is timed on.
func checkAnswerPatternCost(pattern string, now func() time.Time) error {
	for range answerPatternCompileRuns {
		start := now()
		_, _, err := compileAnswerPattern(pattern, maxAnswerPatternInsts)
		if errors.Is(err, ErrAnswerPatternTooComplex) {
			return err
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidAnswer, err)
		}
		took := now().Sub(start)
		if took <= maxAnswerPatternCompile {
			return nil
		}
		if took > hopelessAnswerPatternCompile {
			break
		}
	}
	return fmt.Errorf("%w: it takes more than %s to compile",
		ErrAnswerPatternTooComplex, maxAnswerPatternCompile)
}

// instsAtLeast is a lower bound on the instructions the parsed re compiles to
// once simplified, saturating at limit+1: what syntax.Compile always emits for
// a node, whatever Simplify makes of the nodes around it. A literal compiles
// to one a rune; a class, a wildcard, an anchor or an empty match to one; a
// capture to two around its operand; x{n,m} to m copies of x, x{n,} to at
// least one, and x{0} to a no-op.
func instsAtLeast(re *syntax.Regexp, limit int) int {
	n := 0
	switch re.Op {
	case syntax.OpLiteral:
		n = len(re.Rune)
	case syntax.OpCharClass, syntax.OpAnyChar, syntax.OpAnyCharNotNL,
		syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText,
		syntax.OpWordBoundary, syntax.OpNoWordBoundary, syntax.OpEmptyMatch:
		n = 1
	case syntax.OpCapture:
		n = 2 + instsAtLeast(re.Sub[0], limit)
	case syntax.OpRepeat:
		if re.Max == 0 {
			return 1
		}
		copies := re.Max
		if copies == -1 {
			copies = max(re.Min, 1)
		}
		n = copies * instsAtLeast(re.Sub[0], limit)
	default:
		for _, sub := range re.Sub {
			if n += instsAtLeast(sub, limit); n > limit {
				break
			}
		}
	}
	return min(n, limit+1)
}
