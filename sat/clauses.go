package sat

import (
	"strings"
)

type status uint8

const (
	statusDeleted   status = 0b001
	statusLearnt    status = 0b010
	statusProtected status = 0b100
)

type Clause struct {
	activity float64

	// The clause's literals. The slice contains at least two literals if the
	// clause is active, it is nil if the clause has been marked as deleted.
	literals []Literal

	// This is used to speed-up the search for a new literal to watch by
	// starting the search from the position at which the previous watched
	// literal was swapped in (if such literal exists). This value must always
	// be in [2, len(literals) - 1].
	prevPos int

	// The literal block distance used to estimate the quality of the clause.
	lbd uint32

	// If true, the clause will not be deleted in the next clause DB clean up.
	// This is only relevant to learnt clauses.
	statusMask status
}

func (c *Clause) isProtected() bool {
	return c.statusMask&statusProtected != 0
}

func (c *Clause) setProtected() {
	c.statusMask |= statusProtected
}

func (c *Clause) setUnprotected() {
	c.statusMask &= ^statusProtected
}

func (c *Clause) isLearnt() bool {
	return c.statusMask&statusLearnt != 0
}

func newClause(s *Solver, literals []Literal, learnt bool) (*Clause, bool) {
	switch len(literals) {
	case 0:
		// Empty clauses cannot be valid.
		return nil, false
	case 1:
		// Directly enqueue unit facts.
		return nil, s.enqueue(literals[0], nil)
	default:
		// Actually create the clause.
		c := &Clause{
			prevPos:  2, // no previous literal
			literals: make([]Literal, len(literals)),
		}

		copy(c.literals, literals)

		if learnt {
			c.statusMask |= statusLearnt

			wl := 1
			maxLevel := s.assignLevels[c.literals[1].VarID()]
			for i := 2; i < len(c.literals); i++ {
				if level := s.assignLevels[c.literals[i].VarID()]; level > maxLevel {
					maxLevel = level
					wl = i
				}
			}
			c.literals[wl], c.literals[1] = c.literals[1], c.literals[wl]
		}

		s.Watch(c, c.literals[0].Opposite(), c.literals[1])
		s.Watch(c, c.literals[1].Opposite(), c.literals[0])

		return c, true
	}
}

func (c *Clause) locked(solver *Solver) bool {
	return solver.assignReasons[c.literals[0].VarID()] == c
}

func (c *Clause) Delete(s *Solver) {
	c.statusMask |= statusDeleted

	s.Unwatch(c, c.literals[0].Opposite())
	s.Unwatch(c, c.literals[1].Opposite())

	// Cut the reference to the slice of literals so that it can be garbage
	// collected even if the clause itself is still referenced.
	c.literals = nil
}

func (c *Clause) Simplify(s *Solver) bool {
	for _, lit := range c.literals {
		if s.LitValue(lit) == True {
			return true
		}
	}

	// After root-level propagation succeeds without conflict, any unsatisfied
	// clause has non-False watched literals at indices 0 and 1, so only
	// literals[2:] can contain False literals to compact away.
	k := 2
	for _, lit := range c.literals[2:] {
		if s.LitValue(lit) != False {
			c.literals[k] = lit
			k++
		}
	}
	c.literals = c.literals[:k]
	return false
}

// propResult describes how Solver.Propagate should handle a clause's watcher
// after propagating a falsified literal in the clause.
type propResult uint8

const (
	// propMoved means the clause found another non-false literal and moved its
	// watch there, so the watcher should be dropped from the current watch list.
	propMoved propResult = iota

	// propKeep means the clause stays on the current watch list with the
	// returned guard literal (it is either already satisfied or unit-propagated).
	propKeep

	// propConflict means the clause is falsified (conflicting) and stays on the
	// current watch list with the returned guard literal; propagation must stop.
	propConflict
)

func (c *Clause) propagate(s *Solver, opp Literal) (propResult, Literal) {
	lits := c.literals
	// Make sure that the triggering literal is lits[1]. This simplifies
	// the rest of this function as lits[0] is always the literal to be
	// potentially enqueued (if all other literals are false).
	if lits[0] == opp {
		lits[0] = lits[1]
		lits[1] = opp
	}

	// If lits[0] is True, then the clause is already true.
	first := lits[0]
	if s.LitValue(first) == True {
		return propKeep, first
	}

	// Look for a new literal to watch, starting from the position of the
	// previous watched literal. Reset prevPos if it became invalid after
	// clause simplification.
	if c.prevPos >= len(lits) {
		c.prevPos = 2
	}
	for i, lit := range lits[c.prevPos:] {
		if s.LitValue(lit) != False {
			c.prevPos += i
			lits[1] = lit
			lits[c.prevPos] = opp
			s.Watch(c, lit.Opposite(), first)
			return propMoved, NoLiteral
		}
	}
	for i, lit := range lits[2:c.prevPos] {
		if s.LitValue(lit) != False {
			c.prevPos = i + 2
			lits[1] = lit
			lits[c.prevPos] = opp
			s.Watch(c, lit.Opposite(), first)
			return propMoved, NoLiteral
		}
	}

	// Attempt to assign the first literal to True to satisfy the clause as all
	// other literals in lits[1:] are False.
	if s.enqueue(first, c) {
		return propKeep, first
	}
	return propConflict, first
}

func (c *Clause) explainConflict(outReason *[]Literal) {
	exp := (*outReason)[:0]
	for _, l := range c.literals {
		exp = append(exp, l.Opposite())
	}
	*outReason = exp
}

func (c *Clause) explainAssign(outReason *[]Literal) {
	exp := (*outReason)[:0]
	for _, l := range c.literals[1:] {
		exp = append(exp, l.Opposite())
	}
	*outReason = exp
}

func (c *Clause) String() string {
	if len(c.literals) == 0 {
		return "Clause[]"
	}
	sb := strings.Builder{}
	sb.WriteString("Clause[")
	sb.WriteString(c.literals[0].String())
	for _, l := range c.literals[1:] {
		sb.WriteByte(' ')
		sb.WriteString(l.String())
	}
	sb.WriteByte(']')
	return sb.String()
}
