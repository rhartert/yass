package sat

import (
	"slices"
	"testing"
)

func TestAddClause_DuplicateFalsifiedLiteral_Unsat(t *testing.T) {
	s := NewDefaultSolver()
	x := s.AddVariable()

	if err := s.AddClause([]Literal{NegativeLiteral(x)}); err != nil {
		t.Fatalf("AddClause(!x) failed: %v", err)
	}
	// [x, x] when x is already False at level 0 must become empty (UNSAT), not panic.
	if err := s.AddClause([]Literal{PositiveLiteral(x), PositiveLiteral(x)}); err != nil {
		t.Fatalf("AddClause(x, x) failed: %v", err)
	}

	if got := s.Solve(); got != False {
		t.Fatalf("Solve() = %v, want False", got)
	}
}

func TestAddClause_DuplicateFalsifiedLiteral_BecomesUnit(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	x := s.AddVariable()

	if err := s.AddClause([]Literal{NegativeLiteral(x)}); err != nil {
		t.Fatalf("AddClause(!x) failed: %v", err)
	}
	// [a, x, x] when x is False must simplify to unit [a].
	if err := s.AddClause([]Literal{PositiveLiteral(a), PositiveLiteral(x), PositiveLiteral(x)}); err != nil {
		t.Fatalf("AddClause(a, x, x) failed: %v", err)
	}

	if got := s.Solve(); got != True {
		t.Fatalf("Solve() = %v, want True", got)
	}
	if len(s.Models) != 1 || !s.Models[0][a] || s.Models[0][x] {
		t.Fatalf("unexpected model: %v (want a=true, x=false)", s.Models)
	}
}

func TestAddClause_DuplicateUnknownLiterals(t *testing.T) {
	s := NewDefaultSolver()
	x := s.AddVariable()

	// [x, x] simplifies to unit [x].
	if err := s.AddClause([]Literal{PositiveLiteral(x), PositiveLiteral(x)}); err != nil {
		t.Fatalf("AddClause(x, x) failed: %v", err)
	}
	if got := s.Solve(); got != True {
		t.Fatalf("Solve() = %v, want True", got)
	}
	if len(s.Models) != 1 || !s.Models[0][x] {
		t.Fatalf("unexpected model: %v (want x=true)", s.Models)
	}
}

func TestAddClause_Tautology(t *testing.T) {
	s := NewDefaultSolver()
	x := s.AddVariable()

	if err := s.AddClause([]Literal{NegativeLiteral(x)}); err != nil {
		t.Fatalf("AddClause(!x) failed: %v", err)
	}
	// [x, !x] is a tautology even when x is False.
	if err := s.AddClause([]Literal{PositiveLiteral(x), NegativeLiteral(x)}); err != nil {
		t.Fatalf("AddClause(x, !x) failed: %v", err)
	}
	if got := s.Solve(); got != True {
		t.Fatalf("Solve() = %v, want True", got)
	}
}

func TestAddClause_DoesNotMutateInputSlice(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()
	x := s.AddVariable()

	if err := s.AddClause([]Literal{NegativeLiteral(x)}); err != nil {
		t.Fatalf("AddClause(!x) failed: %v", err)
	}

	input := []Literal{PositiveLiteral(a), PositiveLiteral(x), PositiveLiteral(b), PositiveLiteral(a)}
	orig := slices.Clone(input)

	if err := s.AddClause(input); err != nil {
		t.Fatalf("AddClause failed: %v", err)
	}
	if !slices.Equal(input, orig) {
		t.Fatalf("AddClause mutated input slice: got %v, want %v", input, orig)
	}
}

func TestSimplify_DoesNotLeaveDanglingWatchers(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()
	d := s.AddVariable()

	// Clause [a, b, d] watches !a (guard b) and !b (guard a).
	if err := s.AddClause([]Literal{PositiveLiteral(a), PositiveLiteral(b), PositiveLiteral(d)}); err != nil {
		t.Fatalf("AddClause failed: %v", err)
	}

	// Assume !b at level 1 and propagate: swaps b with d so literals become
	// [a, d, b], while !a's watcher still keeps guard b.
	s.assume(NegativeLiteral(b))
	if conflict := s.Propagate(); conflict != nil {
		t.Fatalf("unexpected conflict: %v", conflict)
	}
	s.backtrackTo(0)

	// At level 0, set b=True and a=False. Propagating !a hits guard b==True
	// and skips c.Propagate, leaving literals=[a(False), d(Unknown), b(True)].
	if err := s.AddClause([]Literal{PositiveLiteral(b)}); err != nil {
		t.Fatalf("AddClause(b) failed: %v", err)
	}
	if err := s.AddClause([]Literal{NegativeLiteral(a)}); err != nil {
		t.Fatalf("AddClause(!a) failed: %v", err)
	}

	if ok := s.Simplify(); !ok {
		t.Fatalf("Simplify() = false, want true")
	}

	// After Simplify deletes the satisfied clause, no watcher list may retain
	// a reference to a deleted clause.
	for lit, list := range s.watchers {
		for _, w := range list {
			if w.clause.statusMask&statusDeleted != 0 || w.clause.literals == nil {
				t.Fatalf("watcher list for lit %v still references deleted clause", Literal(lit))
			}
		}
	}
}

func TestSimplify_RemovesFalsifiedUnwatchedLiterals(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()
	c := s.AddVariable()
	d := s.AddVariable()

	if err := s.AddClause([]Literal{PositiveLiteral(a), PositiveLiteral(b), PositiveLiteral(c), PositiveLiteral(d)}); err != nil {
		t.Fatalf("AddClause failed: %v", err)
	}
	if err := s.AddClause([]Literal{NegativeLiteral(c)}); err != nil {
		t.Fatalf("AddClause(!c) failed: %v", err)
	}

	if ok := s.Simplify(); !ok {
		t.Fatalf("Simplify() = false, want true")
	}
	if len(s.constraints) != 1 {
		t.Fatalf("len(constraints) = %d, want 1", len(s.constraints))
	}
	want := []Literal{PositiveLiteral(a), PositiveLiteral(b), PositiveLiteral(d)}
	if !slices.Equal(s.constraints[0].literals, want) {
		t.Fatalf("simplified clause literals = %v, want %v", s.constraints[0].literals, want)
	}
}

func TestNewClause_LearntPreservesAssertingLiteral(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()
	c := s.AddVariable()

	// Unassigned literals must not panic with wl == -1.
	cl, ok := newClause(s, []Literal{PositiveLiteral(a), PositiveLiteral(b)}, true)
	if !ok || cl == nil {
		t.Fatalf("newClause(unassigned, learnt=true) failed")
	}
	cl.Delete(s)

	// Assign b at level 1, c at level 2, a at level 3.
	// newClause must keep literals[0] (a) in place and watch the highest-level
	// literal among literals[1:] (c) at index 1.
	s.assume(PositiveLiteral(b)) // level 1
	s.assume(PositiveLiteral(c)) // level 2
	s.assume(PositiveLiteral(a)) // level 3

	cl, ok = newClause(s, []Literal{PositiveLiteral(a), PositiveLiteral(b), PositiveLiteral(c)}, true)
	if !ok || cl == nil {
		t.Fatalf("newClause(learnt=true) failed")
	}
	if cl.literals[0] != PositiveLiteral(a) {
		t.Fatalf("literals[0] = %v, want %v (asserting literal must not be moved)", cl.literals[0], PositiveLiteral(a))
	}
	if cl.literals[1] != PositiveLiteral(c) {
		t.Fatalf("literals[1] = %v, want %v (highest-level literal in literals[1:])", cl.literals[1], PositiveLiteral(c))
	}
}

