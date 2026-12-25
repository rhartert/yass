package sat

import "testing"

func TestResetSet_ZeroValueIsEmpty(t *testing.T) {
	var rs ResetSet
	rs.Expand()
	rs.Expand()

	if rs.Contains(0) || rs.Contains(1) {
		t.Fatalf("fresh ResetSet should be empty, got Contains(0)=%v Contains(1)=%v", rs.Contains(0), rs.Contains(1))
	}

	rs.Add(1)
	if rs.Contains(0) || !rs.Contains(1) {
		t.Fatalf("after Add(1): got Contains(0)=%v Contains(1)=%v, want false, true", rs.Contains(0), rs.Contains(1))
	}
}

func TestResetSet_ClearAndWraparound(t *testing.T) {
	var rs ResetSet
	for range 4 {
		rs.Expand()
	}

	rs.Add(0)
	rs.Add(2)
	if !rs.Contains(0) || rs.Contains(1) || !rs.Contains(2) || rs.Contains(3) {
		t.Fatalf("unexpected membership before Clear")
	}

	rs.Clear()
	for i := range 4 {
		if rs.Contains(i) {
			t.Fatalf("Contains(%d) = true after Clear, want false", i)
		}
	}

	// Exercise uint16 timestamp wraparound (65536 clears).
	rs.Add(0)
	for range 65536 {
		rs.Clear()
		if rs.Contains(0) {
			t.Fatalf("Contains(0) = true after Clear during wraparound")
		}
		rs.Add(1)
		if !rs.Contains(1) {
			t.Fatalf("Contains(1) = false immediately after Add(1)")
		}
	}
	rs.Clear()
	for i := range 4 {
		if rs.Contains(i) {
			t.Fatalf("Contains(%d) = true after wraparound Clear", i)
		}
	}
}
