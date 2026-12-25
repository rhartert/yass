package sat

import "testing"

func TestLBool_Opposite(t *testing.T) {
	tests := []struct {
		in   LBool
		want LBool
	}{
		{in: True, want: False},
		{in: False, want: True},
		{in: Unknown, want: Unknown},
	}

	for _, tc := range tests {
		if got := tc.in.Opposite(); got != tc.want {
			t.Errorf("(%v).Opposite() = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestLBool_Lift(t *testing.T) {
	tests := []struct {
		in   bool
		want LBool
	}{
		{in: true, want: True},
		{in: false, want: False},
	}

	for _, tc := range tests {
		if got := Lift(tc.in); got != tc.want {
			t.Errorf("Lift(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestLBool_String(t *testing.T) {
	tests := []struct {
		in   LBool
		want string
	}{
		{in: True, want: "true"},
		{in: False, want: "false"},
		{in: Unknown, want: "unknown"},
	}

	for _, tc := range tests {
		if got := tc.in.String(); got != tc.want {
			t.Errorf("(%d).String() = %q, want %q", tc.in, got, tc.want)
		}
	}
}
