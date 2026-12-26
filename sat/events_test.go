package sat

import (
	"math"
	"testing"
)

func TestEventKindString(t *testing.T) {
	tests := []struct {
		kind EventKind
		want string
	}{
		{EventStart, "start"},
		{EventProgress, "progress"},
		{EventRestart, "restart"},
		{EventReduceDB, "reduce_db"},
		{EventFinish, "finish"},
		{EventKind(99), "unknown"},
	}

	for _, tc := range tests {
		if got := tc.kind.String(); got != tc.want {
			t.Errorf("EventKind(%d).String() = %q, want %q", tc.kind, got, tc.want)
		}
	}
}

func TestSolver_OnEvent_SATAndUNSAT(t *testing.T) {
	t.Run("SAT", func(t *testing.T) {
		var events []SearchEvent
		opts := DefaultOptions
		opts.OnEvent = func(ev SearchEvent) {
			events = append(events, ev)
		}

		s := NewSolver(opts)
		a := s.AddVariable()
		b := s.AddVariable()
		if err := s.AddClause([]Literal{PositiveLiteral(a), PositiveLiteral(b)}); err != nil {
			t.Fatalf("AddClause failed: %v", err)
		}

		if got := s.Solve(); got != True {
			t.Fatalf("Solve() = %v, want True", got)
		}

		if len(events) < 2 {
			t.Fatalf("got %d events, want at least 2 (start and finish)", len(events))
		}
		first, last := events[0], events[len(events)-1]
		if first.Kind != EventStart {
			t.Errorf("first event kind = %v, want EventStart", first.Kind)
		}
		if first.Variables != 2 || first.Constraints != 1 {
			t.Errorf("start event dims = (%d vars, %d clauses), want (2, 1)", first.Variables, first.Constraints)
		}
		if first.Status != Unknown {
			t.Errorf("start event status = %v, want Unknown", first.Status)
		}

		if last.Kind != EventFinish {
			t.Errorf("last event kind = %v, want EventFinish", last.Kind)
		}
		if last.Status != True {
			t.Errorf("finish event status = %v, want True", last.Status)
		}
		if math.IsNaN(last.MeanCoreLBD) || last.MeanCoreLBD != 0 {
			t.Errorf("finish MeanCoreLBD = %v, want 0 when Cores == 0", last.MeanCoreLBD)
		}
		if last.Elapsed < 0 {
			t.Errorf("finish Elapsed = %v, want >= 0", last.Elapsed)
		}
	})

	t.Run("UNSAT_with_restarts", func(t *testing.T) {
		var events []SearchEvent
		opts := DefaultOptions
		opts.OnEvent = func(ev SearchEvent) {
			events = append(events, ev)
		}

		// Pigeonhole PHP(6, 5): 6 pigeons into 5 holes is UNSAT and requires
		// enough conflicts (>100) to trigger at least one EventRestart.
		s := NewSolver(opts)
		pigeons, holes := 6, 5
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

		if got := s.Solve(); got != False {
			t.Fatalf("Solve() = %v, want False", got)
		}

		sawRestart := false
		for _, ev := range events {
			if math.IsNaN(ev.MeanCoreLBD) {
				t.Fatalf("event %v has NaN MeanCoreLBD", ev.Kind)
			}
			if ev.Kind == EventRestart {
				sawRestart = true
			}
		}
		if !sawRestart {
			t.Errorf("expected at least one EventRestart on PHP(6,5), got %d events", len(events))
		}
		last := events[len(events)-1]
		if last.Kind != EventFinish || last.Status != False {
			t.Errorf("last event = (%v, %v), want (EventFinish, False)", last.Kind, last.Status)
		}
	})

	t.Run("zero_startTime_on_direct_Search", func(t *testing.T) {
		var events []SearchEvent
		opts := DefaultOptions
		opts.OnEvent = func(ev SearchEvent) {
			events = append(events, ev)
		}
		s := NewSolver(opts)
		s.emitEvent(EventProgress, Unknown)

		if len(events) != 1 {
			t.Fatalf("got %d events, want 1", len(events))
		}
		if events[0].Elapsed != 0 {
			t.Errorf("Elapsed = %v, want 0 when startTime is zero", events[0].Elapsed)
		}
	})
}
