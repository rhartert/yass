package sat

import (
	"math"
	"testing"
)

func TestEMA(t *testing.T) {
	tests := []struct {
		name    string
		decay   float64
		samples []float64
		want    []float64
	}{
		{
			name:    "half_decay",
			decay:   0.5,
			samples: []float64{10, 20, 3},
			want:    []float64{10, 15, 9},
		},
		{
			name:    "high_decay",
			decay:   0.9,
			samples: []float64{10, 20, 0},
			want:    []float64{10, 11, 9.9},
		},
		{
			name:    "zero_decay_tracks_latest",
			decay:   0.0,
			samples: []float64{4, 7, 2},
			want:    []float64{4, 7, 2},
		},
		{
			name:    "unit_decay_keeps_first",
			decay:   1.0,
			samples: []float64{4, 7, 2},
			want:    []float64{4, 4, 4},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ema := NewEMA(tc.decay)
			if got := ema.Val(); got != 0 {
				t.Fatalf("initial Val() = %g, want 0", got)
			}
			for i, x := range tc.samples {
				ema.Add(x)
				if got := ema.Val(); math.Abs(got-tc.want[i]) > 1e-12 {
					t.Errorf("step %d after Add(%g): Val() = %g, want %g", i, x, got, tc.want[i])
				}
			}
		})
	}
}
