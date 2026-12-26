package sat

import (
	"math"
	"testing"
)

func TestVarOrder_ScoreOrder(t *testing.T) {
	s := NewDefaultSolver()
	v0 := s.AddVariable()
	v1 := s.AddVariable()
	v2 := s.AddVariable()

	s.order.BumpScore(v1)
	s.order.BumpScore(v2)
	s.order.BumpScore(v2)

	want := []Literal{PositiveLiteral(v2), PositiveLiteral(v1), PositiveLiteral(v0)}
	for i, w := range want {
		if got := s.order.NextDecision(s); got != w {
			t.Fatalf("decision %d = %v, want %v", i, got, w)
		}
	}
}

func TestVarOrder_SkipsAssignedVariables(t *testing.T) {
	s := NewDefaultSolver()
	v0 := s.AddVariable()
	v1 := s.AddVariable()

	s.order.BumpScore(v1)
	s.enqueue(PositiveLiteral(v1), nil)

	if got := s.order.NextDecision(s); got != PositiveLiteral(v0) {
		t.Fatalf("NextDecision() = %v, want %v (v1 is already assigned)", got, PositiveLiteral(v0))
	}
}

func TestVarOrder_PhaseSaving(t *testing.T) {
	tests := []struct {
		name        string
		phaseSaving bool
		reinsertVal LBool
		want        Literal
	}{
		{name: "enabled_false", phaseSaving: true, reinsertVal: False, want: NegativeLiteral(0)},
		{name: "enabled_true", phaseSaving: true, reinsertVal: True, want: PositiveLiteral(0)},
		{name: "enabled_unknown", phaseSaving: true, reinsertVal: Unknown, want: PositiveLiteral(0)},
		{name: "disabled_false", phaseSaving: false, reinsertVal: False, want: PositiveLiteral(0)},
		{name: "disabled_true", phaseSaving: false, reinsertVal: True, want: PositiveLiteral(0)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ops := DefaultOptions
			ops.PhaseSaving = tc.phaseSaving
			s := NewSolver(ops)
			v := s.AddVariable()

			_ = s.order.NextDecision(s)
			s.order.Reinsert(v, tc.reinsertVal)

			if got := s.order.NextDecision(s); got != tc.want {
				t.Errorf("NextDecision() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestVarOrder_BumpWhilePoppedAndReinsert(t *testing.T) {
	s := NewDefaultSolver()
	v0 := s.AddVariable()
	v1 := s.AddVariable()

	// Pop v0, bump it twice while out of the heap, bump v1 once, then reinsert v0.
	_ = s.order.NextDecision(s)
	s.order.BumpScore(v0)
	s.order.BumpScore(v0)
	s.order.BumpScore(v1)
	s.order.Reinsert(v0, True)

	if got := s.order.NextDecision(s); got != PositiveLiteral(v0) {
		t.Fatalf("NextDecision() = %v, want %v (higher score after reinsert)", got, PositiveLiteral(v0))
	}
}

func TestVarOrder_DecayAndRescaling(t *testing.T) {
	t.Run("rescale_via_decay", func(t *testing.T) {
		vo := NewVarOrder(0.5, false)
		vo.AddVar(0, true)
		vo.AddVar(0, true)

		vo.BumpScore(0)
		// 0.5^(-400) exceeds 1e100, triggering multiple rescalings.
		for range 400 {
			vo.DecayScores()
		}
		vo.BumpScore(1)

		if math.IsInf(vo.scoreInc, 0) || math.IsNaN(vo.scoreInc) || vo.scoreInc == 0 {
			t.Fatalf("invalid scoreInc after rescaling: %g", vo.scoreInc)
		}
		if vo.scores[1] <= vo.scores[0] {
			t.Fatalf("expected more recently bumped var 1 (%g) > var 0 (%g)", vo.scores[1], vo.scores[0])
		}
	})

	t.Run("rescale_via_bump", func(t *testing.T) {
		s := NewDefaultSolver()
		v0 := s.AddVariable()
		v1 := s.AddVariable()

		s.order.scoreInc = 6e99
		s.order.BumpScore(v0)
		s.order.BumpScore(v1)
		s.order.BumpScore(v1) // pushes v1 > 1e100 and rescales all scores

		if s.order.scores[v1] > 1e100 || s.order.scores[v1] == 0 {
			t.Fatalf("unexpected v1 score after rescaling: %g", s.order.scores[v1])
		}
		if s.order.scoreInc == 0 {
			t.Fatalf("scoreInc underflowed to 0")
		}
		if got := s.order.NextDecision(s); got != PositiveLiteral(v1) {
			t.Fatalf("NextDecision() = %v, want %v (relative heap order preserved)", got, PositiveLiteral(v1))
		}
	})
}
