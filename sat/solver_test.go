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

func TestPropagate_InPlaceCompaction_ConflictAfterMovedWatch(t *testing.T) {
	s := NewDefaultSolver()
	x := s.AddVariable()
	a := s.AddVariable()
	b := s.AddVariable()
	c := s.AddVariable()
	d := s.AddVariable()
	e := s.AddVariable()

	// All five clauses initially watch !x (triggered when x=False).
	// C0: [x, a, b]   -> watch moves from !x to !b when !x propagates.
	// C1: [x, c]      -> guard hit (c=True), stays on !x.
	// C2: [x, d, !e]  -> when e=True and !x propagates, unit-propagates d=True.
	// C3: [x, !d, !e] -> conflicts on !d right after C2, aborts scan.
	// C4: [x, a]      -> trailing watcher after C3, must be preserved on !x.
	if err := s.AddClause([]Literal{PositiveLiteral(x), PositiveLiteral(a), PositiveLiteral(b)}); err != nil {
		t.Fatalf("AddClause C0 failed: %v", err)
	}
	if err := s.AddClause([]Literal{PositiveLiteral(x), PositiveLiteral(c)}); err != nil {
		t.Fatalf("AddClause C1 failed: %v", err)
	}
	if err := s.AddClause([]Literal{PositiveLiteral(x), PositiveLiteral(d), NegativeLiteral(e)}); err != nil {
		t.Fatalf("AddClause C2 failed: %v", err)
	}
	if err := s.AddClause([]Literal{PositiveLiteral(x), NegativeLiteral(d), NegativeLiteral(e)}); err != nil {
		t.Fatalf("AddClause C3 failed: %v", err)
	}
	if err := s.AddClause([]Literal{PositiveLiteral(x), PositiveLiteral(a)}); err != nil {
		t.Fatalf("AddClause C4 failed: %v", err)
	}

	s.assume(PositiveLiteral(c))
	s.assume(PositiveLiteral(e))
	if conflict := s.Propagate(); conflict != nil {
		t.Fatalf("unexpected conflict before assuming !x: %v", conflict)
	}

	// Propagating !x moves C0, keeps C1 (guard hit) and C2 (unit d=True),
	// conflicts on C3, and must preserve trailing watcher C4.
	s.assume(NegativeLiteral(x))
	conflict := s.Propagate()
	if conflict != s.constraints[3] {
		t.Fatalf("Propagate() conflict = %v, want C3 (%v)", conflict, s.constraints[3])
	}

	// Verify exact watcher compaction on !x: [C1, C2, C3, C4].
	got := make([]*Clause, len(s.watchers[NegativeLiteral(x)]))
	for i, w := range s.watchers[NegativeLiteral(x)] {
		got[i] = w.clause
	}
	want := []*Clause{s.constraints[1], s.constraints[2], s.constraints[3], s.constraints[4]}
	if !slices.Equal(got, want) {
		t.Fatalf("watchers[!x] = %v, want %v", got, want)
	}

	// After backtracking to level 0, assuming !x alone must still fire C4 and
	// propagate a=True.
	s.backtrackTo(0)
	s.assume(NegativeLiteral(x))
	if conflict := s.Propagate(); conflict != nil {
		t.Fatalf("unexpected conflict after backtrack: %v", conflict)
	}
	if s.VarValue(a) != True {
		t.Fatalf("VarValue(a) = %v, want True (trailing watcher C4 should fire)", s.VarValue(a))
	}
}

func TestPropagate_InPlaceCompaction_ConflictAtFirstWatcher(t *testing.T) {
	s := NewDefaultSolver()
	y := s.AddVariable()
	x := s.AddVariable()
	d := s.AddVariable()
	b := s.AddVariable()

	// Assuming !y enqueues !x first, then !d, so !x is propagated while d is
	// already False, triggering an immediate conflict at index 0 of watchers[!x].
	if err := s.AddClause([]Literal{PositiveLiteral(y), NegativeLiteral(x)}); err != nil {
		t.Fatalf("AddClause [y, !x] failed: %v", err)
	}
	if err := s.AddClause([]Literal{PositiveLiteral(y), NegativeLiteral(d)}); err != nil {
		t.Fatalf("AddClause [y, !d] failed: %v", err)
	}
	// C0: [x, d] is at index 0 of watchers[!x] and conflicts immediately.
	// C1: [x, b] is at index 1 of watchers[!x] and must remain intact.
	if err := s.AddClause([]Literal{PositiveLiteral(x), PositiveLiteral(d)}); err != nil {
		t.Fatalf("AddClause C0 failed: %v", err)
	}
	if err := s.AddClause([]Literal{PositiveLiteral(x), PositiveLiteral(b)}); err != nil {
		t.Fatalf("AddClause C1 failed: %v", err)
	}

	s.assume(NegativeLiteral(y))
	if conflict := s.Propagate(); conflict != s.constraints[2] {
		t.Fatalf("Propagate() conflict = %v, want C0 (%v)", conflict, s.constraints[2])
	}

	s.backtrackTo(0)
	s.assume(NegativeLiteral(x))
	if conflict := s.Propagate(); conflict != nil {
		t.Fatalf("unexpected conflict after backtrack: %v", conflict)
	}
	if s.VarValue(b) != True {
		t.Fatalf("VarValue(b) = %v, want True (trailing watcher C1 should fire)", s.VarValue(b))
	}
}

func addPigeonhole(t *testing.T, s *Solver, pigeons, holes int) {
	t.Helper()
	vars := make([][]int, pigeons)
	for p := range pigeons {
		vars[p] = make([]int, holes)
		for h := range holes {
			vars[p][h] = s.AddVariable()
		}
	}
	for p := range pigeons {
		clause := make([]Literal, holes)
		for h := range holes {
			clause[h] = PositiveLiteral(vars[p][h])
		}
		if err := s.AddClause(clause); err != nil {
			t.Fatalf("AddClause failed: %v", err)
		}
	}
	for h := range holes {
		for p1 := range pigeons {
			for p2 := p1 + 1; p2 < pigeons; p2++ {
				if err := s.AddClause([]Literal{NegativeLiteral(vars[p1][h]), NegativeLiteral(vars[p2][h])}); err != nil {
					t.Fatalf("AddClause failed: %v", err)
				}
			}
		}
	}
}

func TestOptions_ReduceDBAndRestartThresholds(t *testing.T) {
	t.Run("defaults_and_zero_fallback", func(t *testing.T) {
		def := NewDefaultSolver()
		if def.conflictBeforeReduce != DefaultOptions.ConflictBeforeReduce ||
			def.conflictBeforeReduceInc != DefaultOptions.ConflictBeforeReduceInc ||
			def.initialRestartConflicts != DefaultOptions.InitialRestartConflicts ||
			def.restartConflictsInc != DefaultOptions.RestartConflictsInc {
			t.Fatalf("NewDefaultSolver() did not apply DefaultOptions thresholds")
		}

		zero := NewSolver(Options{ClauseDecay: 0.999, VariableDecay: 0.95})
		if zero.conflictBeforeReduce != DefaultOptions.ConflictBeforeReduce {
			t.Errorf("conflictBeforeReduce = %d, want %d", zero.conflictBeforeReduce, DefaultOptions.ConflictBeforeReduce)
		}
		if zero.conflictBeforeReduceInc != DefaultOptions.ConflictBeforeReduceInc {
			t.Errorf("conflictBeforeReduceInc = %d, want %d", zero.conflictBeforeReduceInc, DefaultOptions.ConflictBeforeReduceInc)
		}
		if zero.initialRestartConflicts != DefaultOptions.InitialRestartConflicts {
			t.Errorf("initialRestartConflicts = %d, want %d", zero.initialRestartConflicts, DefaultOptions.InitialRestartConflicts)
		}
		if zero.restartConflictsInc != 0 {
			t.Errorf("restartConflictsInc = %d, want 0 (explicit fixed interval)", zero.restartConflictsInc)
		}
	})

	t.Run("custom_reduce_db_threshold", func(t *testing.T) {
		var reduceConflicts []uint64
		opts := DefaultOptions
		opts.ConflictBeforeReduce = 10
		opts.ConflictBeforeReduceInc = 15
		opts.OnEvent = func(ev SearchEvent) {
			if ev.Kind == EventReduceDB {
				reduceConflicts = append(reduceConflicts, ev.Conflicts)
			}
		}

		s := NewSolver(opts)
		addPigeonhole(t, s, 6, 5)
		if got := s.Solve(); got != False {
			t.Fatalf("Solve() = %v, want False", got)
		}

		if len(reduceConflicts) < 2 {
			t.Fatalf("got %d EventReduceDB events, want at least 2 (conflicts=%v)", len(reduceConflicts), reduceConflicts)
		}
		if reduceConflicts[0] < 10 || reduceConflicts[0] >= 50 {
			t.Errorf("first EventReduceDB at %d conflicts, want in [10, 50)", reduceConflicts[0])
		}
		if reduceConflicts[1] < 25 {
			t.Errorf("second EventReduceDB at %d conflicts, want >= 25 (10 + 15)", reduceConflicts[1])
		}
	})

	t.Run("custom_restart_schedule", func(t *testing.T) {
		var restartConflicts []uint64
		opts := DefaultOptions
		opts.InitialRestartConflicts = 5
		opts.RestartConflictsInc = 0
		opts.OnEvent = func(ev SearchEvent) {
			if ev.Kind == EventRestart {
				restartConflicts = append(restartConflicts, ev.Conflicts)
			}
		}

		s := NewSolver(opts)
		addPigeonhole(t, s, 6, 5)
		if got := s.Solve(); got != False {
			t.Fatalf("Solve() = %v, want False", got)
		}

		if len(restartConflicts) < 5 {
			t.Fatalf("got %d EventRestart events, want at least 5 (conflicts=%v)", len(restartConflicts), restartConflicts)
		}
		if restartConflicts[0] > 20 {
			t.Errorf("first EventRestart at %d conflicts, want <= 20 (initial budget 5)", restartConflicts[0])
		}
	})
}
