package sat

import "testing"

func TestLiteral(t *testing.T) {
	tests := []struct {
		lit          Literal
		wantVarID    int
		wantPositive bool
		wantOpposite Literal
		wantString   string
	}{
		{
			lit:          PositiveLiteral(0),
			wantVarID:    0,
			wantPositive: true,
			wantOpposite: NegativeLiteral(0),
			wantString:   "0",
		},
		{
			lit:          NegativeLiteral(0),
			wantVarID:    0,
			wantPositive: false,
			wantOpposite: PositiveLiteral(0),
			wantString:   "!0",
		},
		{
			lit:          PositiveLiteral(5),
			wantVarID:    5,
			wantPositive: true,
			wantOpposite: NegativeLiteral(5),
			wantString:   "5",
		},
		{
			lit:          NegativeLiteral(5),
			wantVarID:    5,
			wantPositive: false,
			wantOpposite: PositiveLiteral(5),
			wantString:   "!5",
		},
		{
			lit:          PositiveLiteral(1000),
			wantVarID:    1000,
			wantPositive: true,
			wantOpposite: NegativeLiteral(1000),
			wantString:   "1000",
		},
		{
			lit:          NegativeLiteral(1000),
			wantVarID:    1000,
			wantPositive: false,
			wantOpposite: PositiveLiteral(1000),
			wantString:   "!1000",
		},
	}

	for _, tc := range tests {
		if got := tc.lit.VarID(); got != tc.wantVarID {
			t.Errorf("(%v).VarID() = %d, want %d", tc.lit, got, tc.wantVarID)
		}
		if got := tc.lit.IsPositive(); got != tc.wantPositive {
			t.Errorf("(%v).IsPositive() = %v, want %v", tc.lit, got, tc.wantPositive)
		}
		if got := tc.lit.Opposite(); got != tc.wantOpposite {
			t.Errorf("(%v).Opposite() = %v, want %v", tc.lit, got, tc.wantOpposite)
		}
		if got := tc.lit.String(); got != tc.wantString {
			t.Errorf("(%v).String() = %q, want %q", tc.lit, got, tc.wantString)
		}
	}
}

func TestNoLiteral(t *testing.T) {
	if NoLiteral == PositiveLiteral(0) || NoLiteral == NegativeLiteral(0) {
		t.Fatalf("NoLiteral (%v) must not collide with variable 0 literals", NoLiteral)
	}
	if got := NoLiteral.String(); got != "none" {
		t.Errorf("NoLiteral.String() = %q, want %q", got, "none")
	}
}
