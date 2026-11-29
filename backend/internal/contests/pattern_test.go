package contests

import (
	"errors"
	"fmt"
	"regexp/syntax"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Sixteen characters, yet nearly two thousand instructions: what a value
// costs to grade follows the program, not the length.
func TestAnswerRejectsAPatternTooComplexToGradeQuickly(t *testing.T) {
	err := checkAnswerPatternCost("(a{0,30}){0,30}b", stillClock)

	if !errors.Is(err, ErrAnswerPatternTooComplex) {
		t.Errorf("checkAnswerPatternCost() = %v, want ErrAnswerPatternTooComplex", err)
	}
}

func TestAnswerAcceptsAnElaboratePatternOfTheKindOrganisersWrite(t *testing.T) {
	err := checkAnswerPatternCost(
		`(?i)(the )?(butler|gardener|cook|maid|driver|nanny|chef|valet|porter|footman)s?`, stillClock)

	if err != nil {
		t.Errorf("checkAnswerPatternCost() = %v, want nil", err)
	}
}

// Each letter is one instruction and the anchors and the match four more, so
// 96 letters are exactly the hundred the bound allows.
func TestAnswerAcceptsAPatternAtTheBoundAndRefusesOnePast(t *testing.T) {
	at, past := strings.Repeat("a", 96), strings.Repeat("a", 97)

	if err := checkAnswerPatternCost(at, stillClock); err != nil {
		t.Errorf("checkAnswerPatternCost() at the bound = %v, want nil", err)
	}
	if err := checkAnswerPatternCost(past, stillClock); !errors.Is(err, ErrAnswerPatternTooComplex) {
		t.Errorf("checkAnswerPatternCost() one past the bound = %v, want ErrAnswerPatternTooComplex", err)
	}
}

// compiledSize is the length of the program package regexp runs for a
// reference pattern: the bound's definition, worked out independently.
func compiledSize(t *testing.T, pattern string) int {
	t.Helper()
	re, err := syntax.Parse(`^(?:`+pattern+`)$`, syntax.Perl)
	if err != nil {
		t.Fatalf("parse %q: %v", pattern, err)
	}
	prog, err := syntax.Compile(re.Simplify())
	if err != nil {
		t.Fatalf("compile %q: %v", pattern, err)
	}
	return len(prog.Inst)
}

// The size may be judged from the parse before the program is built, but
// never differently from the program, for every construct the early count
// walks, around the bound. A Go whose Simplify shrank one of them would make
// that count refuse patterns the program fits; this test sees it only for
// the shapes listed.
func TestThePatternBoundIsTheCompiledProgramsSize(t *testing.T) {
	var patterns []string
	for n := 90; n <= 100; n++ {
		patterns = append(patterns,
			fmt.Sprintf("a{%d}", n-4), fmt.Sprintf("a{0,%d}", n/2), fmt.Sprintf("(?:ab){%d}", n/2-2),
			fmt.Sprintf("(a){%d}", n/4), fmt.Sprintf("(?i)x{%d}", n-4), fmt.Sprintf(`\pL*\pL{%d}`, n-6),
			fmt.Sprintf("(?:a{0,3}){%d}", n/8), fmt.Sprintf("(?:a|b){%d,}", n/3), strings.Repeat("a?", n/2-2),
			fmt.Sprintf("[a-z]{%d}", n-4), fmt.Sprintf("(?:.*a){%d}", n/3), fmt.Sprintf("(?:x+y?)+z{%d}", n-10),
			strings.TrimSuffix(strings.Repeat("ab|", n/3), "|"),
			// Captures, empty groups and empty alternatives, and x{0}.
			strings.Repeat("()", n/3), fmt.Sprintf("(?:()){%d}", n/3), strings.Repeat("(?:)", n-4),
			strings.Repeat("(|)", n/4), fmt.Sprintf("(?:|a){%d}", n/3), fmt.Sprintf("(?:a{0}b){%d}", n/2),
			fmt.Sprintf("(?:(a)|()){%d}", n/6), fmt.Sprintf(`(?:\b^$){%d}`, n/4), fmt.Sprintf("(?:(?:x{0}){2,8}){%d}", n/2))
	}
	for _, pattern := range patterns {
		_, _, err := compileAnswerPattern(pattern, maxAnswerPatternInsts)
		refused := errors.Is(err, ErrAnswerPatternTooComplex)
		if want := compiledSize(t, pattern) > 100; refused != want {
			t.Errorf("%q compiles to %d instructions: refused = %v, want %v", pattern, compiledSize(t, pattern), refused, want)
		}
	}
}

// A pattern a thousand times past the bound is refused from its parse, before
// a program of a million instructions or more is built and thrown away.
func TestAPatternFarPastTheBoundIsRefusedWithoutBeingCompiled(t *testing.T) {
	for _, pattern := range []string{
		"(" + strings.Repeat(".", 990) + "){1000}",
		"(?:" + strings.Repeat("()", 495) + "){1000}",
		"(?:" + strings.Repeat("()*", 330) + "){1000}",
		"(?:" + strings.Repeat("(|)", 330) + "){1000}",
		"(?:" + strings.Repeat("(?:)", 247) + "){1000}",
		"(?:((?:(?:(?:ab){0}){2,8}){0,6})){11,16}",
	} {
		a := Answer{MatchKind: MatchRegex, Value: pattern}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)

		err := a.Validate()

		runtime.ReadMemStats(&after)
		if !errors.Is(err, ErrAnswerPatternTooComplex) {
			t.Fatalf("Validate(%.30q) = %v, want ErrAnswerPatternTooComplex", pattern, err)
		}
		// Compiled, the first allocates about 470 MiB.
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 32<<20 {
			t.Errorf("Validate(%.30q) allocated %d MiB, want it refused before it is compiled", pattern, allocated>>20)
		}
	}
}

// The bound is on what a pattern compiles to; an exact answer compiles to
// nothing.
func TestAnswerBoundsOnlyAPatternsProgram(t *testing.T) {
	a := Answer{MatchKind: MatchExact, Value: "(a{0,30}){0,30}b"}

	if err := a.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

// A pattern that does not parse is invalid, whatever it names: the parse
// comes before any measure of its cost.
func TestAPatternThatDoesNotParseIsInvalidWhateverItCosts(t *testing.T) {
	a := Answer{MatchKind: MatchRegex, Value: strings.Repeat(`(?i)[\p{Ll}\p{Lu}]`, 49) + "("}

	err := a.Validate()

	if !errors.Is(err, ErrInvalidAnswer) || errors.Is(err, ErrAnswerPatternTooComplex) {
		t.Errorf("Validate() = %v, want ErrInvalidAnswer alone", err)
	}
}

// stillClock times every compile at nothing, for the tests of a pattern's
// size, which a slow machine must not decide.
func stillClock() time.Time { return time.Time{} }

// compilesTaking is a clock on which each compile checkAnswerPatternCost
// times takes the next of the given durations, and the count of compiles it
// timed.
func compilesTaking(took ...time.Duration) (now func() time.Time, timed func() int) {
	var (
		at    time.Time
		reads int
	)
	now = func() time.Time {
		if reads%2 == 1 {
			at = at.Add(took[reads/2])
		}
		reads++
		return at
	}
	return now, func() int { return reads / 2 }
}

func TestAPatternSlowToCompileThreeTimesRunningIsRefused(t *testing.T) {
	now, timed := compilesTaking(maxAnswerPatternCompile+1, 5*time.Millisecond, maxAnswerPatternCompile+1)

	err := checkAnswerPatternCost("(the )?butler", now)

	if !errors.Is(err, ErrAnswerPatternTooComplex) {
		t.Errorf("checkAnswerPatternCost() = %v, want ErrAnswerPatternTooComplex", err)
	}
	if timed() != 3 {
		t.Errorf("timed %d compiles, want 3", timed())
	}
}

// One slow compile is a stalled goroutine as likely as a costly pattern.
func TestAPatternIsNotRefusedForOneSlowCompile(t *testing.T) {
	for _, took := range [][]time.Duration{
		{hopelessAnswerPatternCompile, maxAnswerPatternCompile},
		{hopelessAnswerPatternCompile, hopelessAnswerPatternCompile, maxAnswerPatternCompile},
	} {
		now, timed := compilesTaking(took...)

		if err := checkAnswerPatternCost("(the )?butler", now); err != nil {
			t.Errorf("checkAnswerPatternCost() = %v after compiles taking %v, want nil", err, took)
		}
		if timed() != len(took) {
			t.Errorf("timed %d compiles taking %v, want %d", timed(), took, len(took))
		}
	}
}

// No stall explains a compile that far past the limit, and compiling it twice
// more would triple what a refusal costs.
func TestAPatternHopelesslySlowToCompileIsRefusedAtOnce(t *testing.T) {
	now, timed := compilesTaking(hopelessAnswerPatternCompile + 1)

	err := checkAnswerPatternCost("(the )?butler", now)

	if !errors.Is(err, ErrAnswerPatternTooComplex) {
		t.Errorf("checkAnswerPatternCost() = %v, want ErrAnswerPatternTooComplex", err)
	}
	if timed() != 1 {
		t.Errorf("timed %d compiles, want 1", timed())
	}
}

func TestAPatternQuickToCompileIsCompiledOnce(t *testing.T) {
	now, timed := compilesTaking(maxAnswerPatternCompile)

	if err := checkAnswerPatternCost("(the )?butler", now); err != nil {
		t.Fatalf("checkAnswerPatternCost() = %v, want nil", err)
	}
	if timed() != 1 {
		t.Errorf("timed %d compiles, want 1", timed())
	}
}

// Five instructions in all, yet each compile walks most of Unicode three
// times: on the real clock that is several times the limit on any machine.
func TestAnswerRejectsAPatternSlowToCompile(t *testing.T) {
	a := Answer{MatchKind: MatchRegex, Value: `(?i)[` + strings.Repeat(`B-\x{10FFFF}`, 3) + `]`}

	if err := a.Validate(); !errors.Is(err, ErrAnswerPatternTooComplex) {
		t.Errorf("Validate() = %v, want ErrAnswerPatternTooComplex", err)
	}
}

// The program the bound and the cache's weight read is built from the parsed
// pattern with the anchors set around it, and package regexp builds its own
// from the anchored text: the two must be one program, or the bound measures
// a pattern the grader does not run. Held for the shapes listed.
func TestThePatternsProgramIsTheOneTheGraderRuns(t *testing.T) {
	for _, pattern := range []string{
		"", "a", "ab|cd", "a|", "(the )?butler", "(?i)select|выбрать", "(?m)^a$", "(?s).+", "(?U)a+?b*",
		"^a$", `\Aa\z`, `a\b`, "(?i:a)b", "(a)(b)|c", `\pL{1,20}`, `(?i)[\p{L}\p{N}_ -]+`, "[^a-c]x{2,}",
		"(?:a|b)(?:c|d)", "(?:)", "a{0}", `\d{1,3}([ ,.]\d{3})*([.,]\d+)?`,
	} {
		_, prog, err := compileAnswerPattern(pattern, 0)
		if err != nil {
			t.Fatalf("compileAnswerPattern(%q) = %v", pattern, err)
		}
		re, err := syntax.Parse(anchoredAnswerPattern(pattern), syntax.Perl)
		if err != nil {
			t.Fatalf("parse %q anchored: %v", pattern, err)
		}
		want, err := syntax.Compile(re.Simplify())
		if err != nil {
			t.Fatalf("compile %q anchored: %v", pattern, err)
		}
		if prog.String() != want.String() {
			t.Errorf("%q: the program measured is\n%s\nand the one package regexp builds is\n%s", pattern, prog, want)
		}
	}
}
