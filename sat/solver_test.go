package sat

import (
	"slices"
	"testing"
)

func TestRescaleClauseActivities_IncludesCores(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()
	c := s.AddVariable()

	// Record a low-LBD clause (will be promoted to cores by ReduceDB) and a
	// high-LBD clause (stays in locals).
	core, ok := newClause(s, []Literal{PositiveLiteral(a), PositiveLiteral(b)}, false)
	if !ok || core == nil {
		t.Fatalf("failed to create core clause")
	}
	core.statusMask |= statusLearnt
	core.lbd = 2
	s.locals = append(s.locals, core)

	local, ok := newClause(s, []Literal{PositiveLiteral(a), PositiveLiteral(c)}, false)
	if !ok || local == nil {
		t.Fatalf("failed to create local clause")
	}
	local.statusMask |= statusLearnt
	local.lbd = 10
	s.locals = append(s.locals, local)

	s.ReduceDB()
	if len(s.cores) != 1 || s.cores[0] != core {
		t.Fatalf("expected core clause in s.cores, got %v", s.cores)
	}

	// Bring clauseInc close to the rescaling threshold and bump both clauses.
	s.clauseInc = 6e99
	s.BumpClaActivity(local)
	s.BumpClaActivity(core)

	// Bumping the core clause repeatedly must rescale core.activity too,
	// rather than triggering repeated rescalings that underflow clauseInc to 0.
	for range 10 {
		s.BumpClaActivity(core)
	}

	if core.activity > 1e100 {
		t.Fatalf("core.activity was not rescaled: %g", core.activity)
	}
	if s.clauseInc == 0 {
		t.Fatalf("clauseInc underflowed to 0")
	}
	if local.activity == 0 {
		t.Fatalf("local.activity underflowed to 0")
	}
}

func TestSimplify_SimplifiesCores(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()
	c := s.AddVariable()
	d := s.AddVariable()

	satisfiedCore, _ := newClause(s, []Literal{PositiveLiteral(a), PositiveLiteral(b)}, false)
	satisfiedCore.statusMask |= statusLearnt
	satisfiedCore.lbd = 2
	shrunkCore, _ := newClause(s, []Literal{PositiveLiteral(b), PositiveLiteral(c), PositiveLiteral(d)}, false)
	shrunkCore.statusMask |= statusLearnt
	shrunkCore.lbd = 3
	s.cores = append(s.cores, satisfiedCore, shrunkCore)

	// Satisfy satisfiedCore (a=True) and falsify one unwatched literal of shrunkCore (d=False).
	if err := s.AddClause([]Literal{PositiveLiteral(a)}); err != nil {
		t.Fatalf("AddClause(a) failed: %v", err)
	}
	if err := s.AddClause([]Literal{NegativeLiteral(d)}); err != nil {
		t.Fatalf("AddClause(!d) failed: %v", err)
	}

	if ok := s.Simplify(); !ok {
		t.Fatalf("Simplify() = false, want true")
	}

	if len(s.cores) != 1 || s.cores[0] != shrunkCore {
		t.Fatalf("expected only shrunkCore to remain in s.cores, got len=%d", len(s.cores))
	}
	want := []Literal{PositiveLiteral(b), PositiveLiteral(c)}
	if !slices.Equal(shrunkCore.literals, want) {
		t.Fatalf("shrunkCore.literals = %v, want %v", shrunkCore.literals, want)
	}
	for lit, list := range s.watchers {
		for _, w := range list {
			if w.clause == satisfiedCore {
				t.Fatalf("watcher list for %v still references deleted core clause", Literal(lit))
			}
		}
	}
}

func TestComputeLBD_MaxDecisionLevel(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()

	// Assign both variables at distinct decision levels (1 and 2 == NumVariables).
	s.assume(PositiveLiteral(a))
	s.assume(PositiveLiteral(b))

	if got := s.computeLBD([]Literal{PositiveLiteral(a), PositiveLiteral(b)}); got != 2 {
		t.Fatalf("computeLBD() = %d, want 2", got)
	}
}

func TestAnalyze_DropsLevel0Literals(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()
	c := s.AddVariable()

	// Add clauses before fixing a=False at level 0 (without calling Simplify)
	// so the clauses still contain the level-0 falsified literal a.
	if err := s.AddClause([]Literal{PositiveLiteral(a), NegativeLiteral(b), PositiveLiteral(c)}); err != nil {
		t.Fatalf("AddClause failed: %v", err)
	}
	if err := s.AddClause([]Literal{PositiveLiteral(a), NegativeLiteral(b), NegativeLiteral(c)}); err != nil {
		t.Fatalf("AddClause failed: %v", err)
	}
	if err := s.AddClause([]Literal{NegativeLiteral(a)}); err != nil {
		t.Fatalf("AddClause(!a) failed: %v", err)
	}
	if conflict := s.Propagate(); conflict != nil {
		t.Fatalf("unexpected level-0 conflict: %v", conflict)
	}

	// Assume b=True at level 1: propagates c=True and conflicts on [a, !b, !c].
	s.assume(PositiveLiteral(b))
	conflict := s.Propagate()
	if conflict == nil {
		t.Fatalf("expected conflict at level 1, got nil")
	}

	learnt, _, backtrackLevel := s.analyze(conflict)
	want := []Literal{NegativeLiteral(b)}
	if !slices.Equal(learnt, want) {
		t.Fatalf("analyze() learnt = %v, want %v (level-0 literal should be omitted)", learnt, want)
	}
	if backtrackLevel != 0 {
		t.Fatalf("analyze() backtrackLevel = %d, want 0", backtrackLevel)
	}
}

func TestSimplify_TracksRootAssignments(t *testing.T) {
	s := NewDefaultSolver()
	a := s.AddVariable()
	b := s.AddVariable()
	c := s.AddVariable()
	d := s.AddVariable()

	if err := s.AddClause([]Literal{PositiveLiteral(a), PositiveLiteral(b), PositiveLiteral(c), PositiveLiteral(d)}); err != nil {
		t.Fatalf("AddClause failed: %v", err)
	}

	// No root assignments yet: Simplify is a no-op with simplifiedAssigns == 0.
	if !s.Simplify() {
		t.Fatalf("Simplify() = false, want true")
	}
	if s.simplifiedAssigns != 0 {
		t.Fatalf("simplifiedAssigns = %d, want 0", s.simplifiedAssigns)
	}

	// Add a root-level unit fact (!c): Simplify must run and update simplifiedAssigns.
	if err := s.AddClause([]Literal{NegativeLiteral(c)}); err != nil {
		t.Fatalf("AddClause(!c) failed: %v", err)
	}
	if !s.Simplify() {
		t.Fatalf("Simplify() = false, want true")
	}
	if s.simplifiedAssigns != 1 {
		t.Fatalf("simplifiedAssigns = %d, want 1", s.simplifiedAssigns)
	}
	want := []Literal{PositiveLiteral(a), PositiveLiteral(b), PositiveLiteral(d)}
	if !slices.Equal(s.constraints[0].literals, want) {
		t.Fatalf("constraints[0].literals = %v, want %v", s.constraints[0].literals, want)
	}

	// Adding another root-level unit (a=True) satisfies the clause and removes it.
	if err := s.AddClause([]Literal{PositiveLiteral(a)}); err != nil {
		t.Fatalf("AddClause(a) failed: %v", err)
	}
	if !s.Simplify() {
		t.Fatalf("Simplify() = false, want true")
	}
	if s.simplifiedAssigns != 2 {
		t.Fatalf("simplifiedAssigns = %d, want 2", s.simplifiedAssigns)
	}
	if len(s.constraints) != 0 {
		t.Fatalf("len(constraints) = %d, want 0", len(s.constraints))
	}
}
