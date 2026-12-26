// Package sat implements a CDCL SAT solver.
package sat

import (
	"fmt"
	"log"
	"sort"
	"time"
)

type Statistics struct {
	Propagations     uint64
	Guards           uint64
	Conflicts        uint64
	Iterations       uint64
	Decisions        uint64
	Restarts         uint64
	TotalCoreLBD     uint64
	AvgConflictLevel EMA
}

type Solver struct {
	// Variable ordering.
	order *VarOrder

	// Whether the solver has reached a top level conflict or not.
	unsat bool

	// Value assigned to each literal.
	assigns []LBool

	// Clause responsible for assigning a variable (nil if unnassigned)
	assignReasons []*Clause

	// Level at which each variable was assigned (-1 if unnassigned).
	assignLevels []int

	// Clause database.
	constraints []*Clause
	cores       []*Clause
	locals      []*Clause

	clauseInc   float64
	clauseDecay float64

	// Threshold in terms of total number of conflicts after which a reduction
	// of the clause DB is triggered. This value is adapted dynamically during
	// search (see below).
	conflictBeforeReduce uint64

	// Number of conflicts by which the above threshold is increased after each
	// reduction of the clause DB. That increment itself is increased by
	// conflictBeforeReduceIncInc after each reduction.
	conflictBeforeReduceInc    uint64
	conflictBeforeReduceIncInc uint64

	// List of watcher for each literal.
	watchers [][]watcher

	// Trail of chronologically assigned literals.
	trail []Literal

	// Stack of positions in the trail corresponding to the different decision
	// levels. It is empty if no decision has been made.
	trailLevels []int

	// Position of the next literal to propagate in the trail. All literals are
	// propagated when propagated == len(trail).
	propagated int

	// Number of root-level assignments already reflected in the clause DB
	// (locals, cores, constraints). Because root assignments are permanent and
	// newly added/learnt clauses already exclude existing level-0 literals,
	// Simplify only needs to scan clauses when NumAssigns() grows past this.
	simplifiedAssigns int

	// Search statistics.
	Statistics Statistics

	// Stop conditions.
	startTime   time.Time
	hasStopCond bool
	maxConflict int64
	timeout     time.Duration

	// Models.
	Models [][]bool

	// Temporary slice used in Analyze to accumulate literals before these are
	// used to create a new learnt clause. Having one shared buffer between all
	// call reduces the overhead of having to grow each time Analye is called.
	tmpLearnts []Literal

	// Used for clause to explain themselves.
	tmpReason []Literal

	// Temporary slice used in NewClause to filter problem clauses without
	// mutating the caller's slice or allocating for discarded/unit clauses.
	tmpClause []Literal

	// Shared by operation that needs to put variables in a set and empty that
	// set efficiently.
	seenVar ResetSet

	// Shared by operation that needs to put the decision levels in a set and
	// empty that set efficiently. This could technically be done using seenVar
	// but some operations (e.g. analyze) needs to maintain both set at the same
	// time.
	seenLevel ResetSet

	onEvent func(SearchEvent)

	// Restart schedule parameters.
	initialRestartConflicts uint64
	restartConflictsInc     uint64
}

// watcher represents a clause attached to the watch list of a literal.
type watcher struct {
	// The watching clause to be propagated when the watched literal becomes
	// true.
	clause *Clause

	// Guard is one of the clause's literals. If it is true, then there is
	// no need to propagate the clause. Note that the guard literal must be
	// different from the watcher literal.
	guard Literal
}

type Options struct {
	ClauseDecay   float64
	VariableDecay float64
	MaxConflicts  int64
	Timeout       time.Duration
	PhaseSaving   bool
	OnEvent       func(SearchEvent)

	// ConflictBeforeReduce is the number of conflicts before the first clause DB
	// reduction. If 0, DefaultOptions.ConflictBeforeReduce is used.
	ConflictBeforeReduce uint64

	// ConflictBeforeReduceInc is added to the clause DB reduction threshold after
	// each reduction. If 0, DefaultOptions.ConflictBeforeReduceInc is used.
	ConflictBeforeReduceInc uint64

	// InitialRestartConflicts is the conflict budget for the first search run
	// before restarting. If 0, DefaultOptions.InitialRestartConflicts is used.
	InitialRestartConflicts uint64

	// RestartConflictsInc is added to the per-run conflict budget after each
	// restart. A value of 0 keeps a fixed restart interval.
	RestartConflictsInc uint64
}

var DefaultOptions = Options{
	ClauseDecay:             0.999,
	VariableDecay:           0.95,
	MaxConflicts:            -1,
	Timeout:                 -1,
	PhaseSaving:             false,
	ConflictBeforeReduce:    20000,
	ConflictBeforeReduceInc: 20000,
	InitialRestartConflicts: 100,
	RestartConflictsInc:     1000,
}

// NewDefaultSolver returns a solver configured with default options. This is
// equivalent to calling NewSolver with DefaultOptions.
func NewDefaultSolver() *Solver {
	return NewSolver(DefaultOptions)
}

func NewSolver(ops Options) *Solver {
	conflictBeforeReduce := ops.ConflictBeforeReduce
	if conflictBeforeReduce == 0 {
		conflictBeforeReduce = DefaultOptions.ConflictBeforeReduce
	}
	conflictBeforeReduceInc := ops.ConflictBeforeReduceInc
	if conflictBeforeReduceInc == 0 {
		conflictBeforeReduceInc = DefaultOptions.ConflictBeforeReduceInc
	}
	initialRestart := ops.InitialRestartConflicts
	if initialRestart == 0 {
		initialRestart = DefaultOptions.InitialRestartConflicts
	}

	s := &Solver{
		clauseDecay:                ops.ClauseDecay,
		clauseInc:                  1,
		order:                      NewVarOrder(ops.VariableDecay, ops.PhaseSaving),
		maxConflict:                -1,
		timeout:                    -1,
		conflictBeforeReduce:       conflictBeforeReduce,
		conflictBeforeReduceInc:    conflictBeforeReduceInc,
		conflictBeforeReduceIncInc: 0,
		initialRestartConflicts:    initialRestart,
		restartConflictsInc:        ops.RestartConflictsInc,
		tmpLearnts:                 make([]Literal, 0, 32),
		tmpReason:                  make([]Literal, 0, 32),
		tmpClause:                  make([]Literal, 0, 32),
		onEvent:                    ops.OnEvent,
	}

	if ops.MaxConflicts >= 0 {
		s.hasStopCond = true
		s.maxConflict = ops.MaxConflicts
	}
	if ops.Timeout >= 0 {
		s.hasStopCond = true
		s.timeout = ops.Timeout
	}

	// Reserve index 0 for decision level 0 so seenLevel covers levels [0, NumVariables].
	s.seenLevel.Expand()

	return s
}

func (s *Solver) shouldStop() bool {
	if !s.hasStopCond {
		return false
	}
	if s.maxConflict >= 0 && uint64(s.maxConflict) <= s.Statistics.Conflicts {
		return true
	}
	if s.timeout >= 0 && s.timeout <= time.Since(s.startTime) {
		return true
	}

	return false
}

func (s *Solver) NumVariables() int {
	return len(s.assigns) / 2
}

func (s *Solver) NumAssigns() int {
	return len(s.trail)
}

func (s *Solver) NumConstraints() int {
	return len(s.constraints)
}

func (s *Solver) NumLearnts() int {
	return len(s.locals)
}

func (s *Solver) VarValue(x int) LBool {
	return s.assigns[PositiveLiteral(x)]
}

func (s *Solver) LitValue(l Literal) LBool {
	return s.assigns[l]
}

func (s *Solver) AddVariable() int {
	index := s.NumVariables()
	s.watchers = append(s.watchers, nil, nil)

	s.seenVar.Expand()
	s.seenLevel.Expand()

	s.assignReasons = append(s.assignReasons, nil)
	s.assignLevels = append(s.assignLevels, -1)
	s.assigns = append(s.assigns, Unknown, Unknown) // one for each literal

	s.order.AddVar(0.0, true)
	return index
}

// Watch registers clause c to be awaken when Literal watch is assigned to true.
func (s *Solver) Watch(c *Clause, watch Literal, guard Literal) {
	s.watchers[watch] = append(s.watchers[watch], watcher{
		clause: c,
		guard:  guard,
	})
}

// Unwatch removes clause c from the list of watchers.
func (s *Solver) Unwatch(c *Clause, watch Literal) {
	j := 0
	for _, w := range s.watchers[watch] {
		if w.clause != c {
			s.watchers[watch][j] = w
			j++
		}
	}
	s.watchers[watch] = s.watchers[watch][:j]
}

func (s *Solver) AddClause(clause []Literal) error {
	if s.decisionLevel() != 0 {
		return fmt.Errorf("can only add clauses at the root level")
	}

	seen := make(map[Literal]struct{}, len(clause))
	s.tmpClause = s.tmpClause[:0]

	for _, lit := range clause {
		// If the opposite literal is in the clause, then the clause is
		// always true.
		if _, ok := seen[lit.Opposite()]; ok {
			return nil
		}

		// Skip duplicate literals.
		if _, ok := seen[lit]; ok {
			continue
		}

		seen[lit] = struct{}{}

		switch s.LitValue(lit) {
		case True:
			return nil // clause is always true
		case False:
			// discard falsified literal
		case Unknown:
			s.tmpClause = append(s.tmpClause, lit)
		}
	}

	c, ok := newClause(s, s.tmpClause, false)
	if c != nil {
		s.constraints = append(s.constraints, c)
	}
	if !ok {
		s.unsat = true
	}

	return nil
}

// Simplify simplifies the clause DB as well as the problem clauses according
// to the root-level assignments. Clauses that are satisfied at the root-level
// are removed.
func (s *Solver) Simplify() bool {
	if l := s.decisionLevel(); l != 0 {
		log.Fatalf("Simplify called on non root-level: %d", l)
	}

	if s.unsat || s.Propagate() != nil {
		s.unsat = true
		return false
	}

	// Root-level assignments are permanent (monotonic), and every clause added
	// since the last Simplify already excludes existing level-0 literals (in
	// AddClause for problem clauses and in analyze for learnt clauses). If no
	// new root assignments were produced by propagation, no clause can be
	// simplified further.
	if s.NumAssigns() == s.simplifiedAssigns {
		return true
	}

	s.simplifyPtr(&s.locals)
	s.simplifyPtr(&s.cores)
	s.simplifyPtr(&s.constraints) // could be turned off

	s.simplifiedAssigns = s.NumAssigns()
	return true
}

// simplifyPtr simplifies the clauses in the given slice and remove clauses that
// are already satisfied.
func (s *Solver) simplifyPtr(clausesPtr *[]*Clause) {
	clauses := *clausesPtr
	j := 0
	for _, c := range clauses {
		if c.Simplify(s) {
			c.Delete(s)
		} else {
			clauses[j] = c
			j++
		}
	}
	*clausesPtr = clauses[:j]
}

func (s *Solver) decisionLevel() int {
	return len(s.trailLevels)
}

func (s *Solver) Solve() LBool {
	numConflicts := s.initialRestartConflicts
	status := Unknown

	s.startTime = time.Now()
	s.Statistics = Statistics{
		AvgConflictLevel: NewEMA(0.9999),
	}

	s.emitEvent(EventStart, Unknown)

	for status == Unknown {
		status = s.Search(numConflicts)
		numConflicts += s.restartConflictsInc

		if s.shouldStop() {
			break
		}
	}

	s.emitEvent(EventFinish, status)

	s.backtrackTo(0)
	return status
}

func (s *Solver) BumpClaActivity(c *Clause) {
	c.activity += s.clauseInc
	if c.activity > 1e100 {
		s.rescaleClauseActivitiesAndIncrement()
	}
}

func (s *Solver) DecayClaActivity() {
	s.clauseInc /= s.clauseDecay // decay activities by bumping increment
	if s.clauseInc > 1e100 {
		s.rescaleClauseActivitiesAndIncrement()
	}
}

func (s *Solver) rescaleClauseActivitiesAndIncrement() {
	s.clauseInc *= 1e-100 // important to keep proportions
	for _, l := range s.locals {
		l.activity *= 1e-100
	}
	for _, c := range s.cores {
		c.activity *= 1e-100
	}
}

func (s *Solver) Propagate() *Clause {
	for s.propagated < len(s.trail) {
		l := s.trail[s.propagated]
		s.propagated++

		opp := l.Opposite()
		ws := s.watchers[l]
		j := 0
		for i := 0; i < len(ws); i++ {
			w := ws[i]
			s.Statistics.Propagations++

			// No need to propagate the clause if its guard is true. This block
			// is not necessary for propagation to behave properly. However, it
			// helps to significantly speed-up computation by avoiding loading
			// clause (in memory) that do not need to be propagated. Note that
			// this alters the order in which clause are propagated and can thus
			// yield to different conflict analysis and learnt clauses.
			if s.LitValue(w.guard) == True {
				s.Statistics.Guards++
				if j != i {
					ws[j] = w
				}
				j++
				continue
			}

			switch res, guard := w.clause.propagate(s, opp); res {
			case propMoved:
				continue
			case propKeep:
				ws[j] = watcher{clause: w.clause, guard: guard}
				j++
			case propConflict:
				ws[j] = watcher{clause: w.clause, guard: guard}
				j++
				if j < i+1 {
					j += copy(ws[j:], ws[i+1:])
					clear(ws[j:])
					s.watchers[l] = ws[:j]
				}
				return w.clause
			}
		}
		clear(ws[j:])
		s.watchers[l] = ws[:j]
	}

	return nil
}

func (s *Solver) enqueue(l Literal, from *Clause) bool {
	switch v := s.LitValue(l); v {
	case False:
		return false // conflicting assignment
	case True:
		return true // already assigned
	default:
		// New fact, store it.
		varID := l.VarID()
		s.assigns[l] = True
		s.assigns[l.Opposite()] = False
		s.assignLevels[varID] = s.decisionLevel()
		s.assignReasons[varID] = from
		s.trail = append(s.trail, l)
		return true
	}
}

func (s *Solver) analyze(conflicting *Clause) ([]Literal, int, int) {
	// Current number of "implication" nodes encountered in the exploration of
	// the decision level. A value of 0 indicates that the exploration has
	// reached a single implication point.
	nImplicationPoints := 0

	// Empty the buffer of literals in which the learnt clause will be stored.
	// Note that the first literal is reserved for the FUIP which is set at the
	// end of this function.
	s.tmpLearnts = s.tmpLearnts[:0]
	s.tmpLearnts = append(s.tmpLearnts, NoLiteral)

	// Clause to generate an explanation, starting with the conflicting clause.
	c := conflicting

	// Position of the next literal on the trail to be inspected. Note that
	// no literal is inspected in the first iteration of the analysis loop as
	// it focuses on explaining the conflict.
	trailTop := len(s.trail)

	s.seenVar.Clear()
	backtrackLevel := 0

	for {
		if c == conflicting {
			c.explainConflict(&s.tmpReason)
		} else {
			c.explainAssign(&s.tmpReason)
		}
		if c.isLearnt() {
			s.BumpClaActivity(c)
		}

		for _, q := range s.tmpReason {
			v := q.VarID()
			if s.seenVar.Contains(v) {
				continue
			}

			s.seenVar.Add(v)

			level := s.assignLevels[v]
			if level == 0 {
				continue
			}
			if level == s.decisionLevel() {
				nImplicationPoints++
				continue
			}

			backtrackLevel = max(backtrackLevel, level)
			s.tmpLearnts = append(s.tmpLearnts, q.Opposite())
		}

		if c.isLearnt() && c.lbd > 2 {
			// Opportunistically recompute the LBD of the clause as all its
			// literals are guaranteed to be assigned at this point.
			newLBD := uint32(s.computeLBD(c.literals))

			// Clauses with an improving LBD are considered interesting and
			// worth protecting for a round.
			if newLBD < 30 && newLBD < c.lbd {
				c.setProtected()
			}
			c.lbd = newLBD
		}

		// Select next literal to look at.
		for {
			trailTop--
			v := s.trail[trailTop].VarID()
			c = s.assignReasons[v]
			if s.seenVar.Contains(v) {
				break
			}
		}

		nImplicationPoints--
		if nImplicationPoints <= 0 {
			break
		}
	}

	s.tmpLearnts[0] = s.trail[trailTop].Opposite()
	lbd := s.computeLBD(s.tmpLearnts)

	return s.tmpLearnts, lbd, backtrackLevel
}

// computeLBD returns the LBD (Literal Block Distance) of the given sequence of
// literals. All literals in the sequence must be assigned.
func (s *Solver) computeLBD(literals []Literal) int {
	lbd := 0
	s.seenLevel.Clear()
	s.seenLevel.Add(0)
	for _, lit := range literals {
		l := s.assignLevels[lit.VarID()]
		if !s.seenLevel.Contains(l) {
			s.seenLevel.Add(l)
			lbd++
		}
	}
	return lbd
}

func (s *Solver) record(clause []Literal, lbd int) {
	c, _ := newClause(s, clause, true)
	if c != nil {
		s.enqueue(clause[0], c)
		s.locals = append(s.locals, c)
		c.lbd = uint32(lbd)

		s.BumpClaActivity(c)
		for _, l := range c.literals {
			s.order.BumpScore(l.VarID())
		}
	}
}

func (s *Solver) Search(nConflicts uint64) LBool {
	s.Statistics.Restarts++

	if s.unsat {
		return False
	}

	conflictLimit := s.Statistics.Conflicts + nConflicts

	for !s.shouldStop() {
		s.Statistics.Iterations++
		if s.Statistics.Iterations%100000 == 0 {
			s.emitEvent(EventProgress, Unknown)
		}

		if conflict := s.Propagate(); conflict != nil {
			s.Statistics.Conflicts++
			s.Statistics.AvgConflictLevel.Add(float64(s.decisionLevel()))

			if s.decisionLevel() == 0 {
				s.unsat = true
				return False
			}

			learntClause, lbd, backtrackLevel := s.analyze(conflict)
			s.backtrackTo(backtrackLevel)

			s.record(learntClause, lbd)

			s.DecayClaActivity()
			s.order.DecayScores()

			continue
		}

		// No Conflict
		// -----------

		if s.decisionLevel() == 0 {
			s.Simplify()
		}

		if s.Statistics.Conflicts >= s.conflictBeforeReduce {
			s.conflictBeforeReduceInc += s.conflictBeforeReduceIncInc
			s.conflictBeforeReduce += s.conflictBeforeReduceInc
			s.ReduceDB()
			s.emitEvent(EventReduceDB, Unknown)
		}

		if s.NumAssigns() == s.NumVariables() { // solution found
			s.saveModel()
			s.backtrackTo(0)
			return True
		}

		if s.Statistics.Conflicts > conflictLimit {
			s.backtrackTo(0)
			s.emitEvent(EventRestart, Unknown)
			return Unknown
		}

		l := s.order.NextDecision(s)
		s.assume(l)
	}

	return Unknown
}

func (s *Solver) ReduceDB() {
	// Collect core clauses.
	k := 0
	for _, c := range s.locals {
		if c.lbd <= 5 {
			s.cores = append(s.cores, c)
			s.Statistics.TotalCoreLBD += uint64(c.lbd)
		} else {
			s.locals[k] = c
			k++
		}
	}
	s.locals = s.locals[:k]

	// Sort learnt clauses from "the worst" to "the best".
	sort.Slice(s.locals, func(i, j int) bool {
		return s.locals[i].activity < s.locals[j].activity
	})

	toDelete := len(s.locals) / 2

	i, j := 0, 0
	for ; i < len(s.locals); i++ {
		c := s.locals[i]

		if toDelete > 0 && !c.locked(s) && c.lbd > 2 && len(c.literals) > 2 && !c.isProtected() {
			toDelete--
			c.Delete(s)
		} else {
			if c.isProtected() {
				c.setUnprotected()
				toDelete++
			}
			s.locals[j] = s.locals[i]
			j++
		}
	}

	s.locals = s.locals[:j]
}

func (s *Solver) backtrackTo(level int) {
	for s.decisionLevel() > level {
		c := len(s.trail) - s.trailLevels[len(s.trailLevels)-1]
		for ; c != 0; c-- {
			s.unnassignedLast()
		}
		s.trailLevels = s.trailLevels[:len(s.trailLevels)-1]
	}
	s.propagated = len(s.trail)
}

func (s *Solver) unnassignedLast() {
	l := s.trail[len(s.trail)-1]
	v := l.VarID()

	s.order.Reinsert(v, s.VarValue(v))
	s.assigns[l] = Unknown
	s.assigns[l.Opposite()] = Unknown
	s.assignReasons[v] = nil
	s.assignLevels[v] = -1

	s.trail = s.trail[:len(s.trail)-1]
}

func (s *Solver) assume(l Literal) bool {
	s.trailLevels = append(s.trailLevels, len(s.trail))
	return s.enqueue(l, nil)
}

func (s *Solver) saveModel() {
	model := make([]bool, s.NumVariables())
	for i := range model {
		lb := s.VarValue(i)
		if lb == Unknown {
			panic("not a model")
		}
		model[i] = lb == True
	}
	s.Models = append(s.Models, model)
}

func (s *Solver) emitEvent(kind EventKind, status LBool) {
	if s.onEvent == nil {
		return
	}
	var elapsed time.Duration
	if !s.startTime.IsZero() {
		elapsed = time.Since(s.startTime)
	}
	var meanCoreLBD float64
	if len(s.cores) > 0 {
		meanCoreLBD = float64(s.Statistics.TotalCoreLBD) / float64(len(s.cores))
	}
	s.onEvent(SearchEvent{
		Kind:             kind,
		Status:           status,
		Elapsed:          elapsed,
		Variables:        s.NumVariables(),
		Constraints:      s.NumConstraints(),
		Locals:           len(s.locals),
		Cores:            len(s.cores),
		Conflicts:        s.Statistics.Conflicts,
		Propagations:     s.Statistics.Propagations,
		Restarts:         s.Statistics.Restarts,
		MeanCoreLBD:      meanCoreLBD,
		AvgConflictLevel: s.Statistics.AvgConflictLevel.Val(),
	})
}
