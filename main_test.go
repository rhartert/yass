package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/rhartert/yass/sat"
)

func TestTableEventHandler(t *testing.T) {
	var buf bytes.Buffer
	h := newTableEventHandler(&buf)

	h(sat.SearchEvent{Kind: sat.EventStart, Variables: 0, Constraints: 0})
	h(sat.SearchEvent{Kind: sat.EventRestart, Elapsed: 150 * time.Millisecond, Conflicts: 100})
	h(sat.SearchEvent{Kind: sat.EventReduceDB, Elapsed: 500 * time.Millisecond, Conflicts: 20000, Variables: 10, Cores: 4, MeanCoreLBD: 2.5, AvgConflictLevel: 3})
	h(sat.SearchEvent{Kind: sat.EventFinish, Status: sat.False, Elapsed: time.Second, Variables: 10})

	out := buf.String()
	if strings.Contains(out, "NaN") {
		t.Fatalf("table output contains NaN:\n%s", out)
	}
	for _, want := range []string{"c variables: 0", "c clauses:   0", "c R ", "c C "} {
		if !strings.Contains(out, want) {
			t.Errorf("table output missing %q:\n%s", want, out)
		}
	}
}

func TestJSONEventHandler(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	h := newJSONEventHandler(logger)

	h(sat.SearchEvent{Kind: sat.EventStart, Variables: 20, Constraints: 91})
	h(sat.SearchEvent{
		Kind:         sat.EventFinish,
		Status:       sat.True,
		Elapsed:      250 * time.Millisecond,
		Variables:    20,
		Constraints:  91,
		Conflicts:    12,
		Propagations: 345,
	})

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d JSON lines, want 2:\n%s", len(lines), buf.String())
	}

	var startRec, finishRec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &startRec); err != nil {
		t.Fatalf("invalid JSON on line 0: %v", err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &finishRec); err != nil {
		t.Fatalf("invalid JSON on line 1: %v", err)
	}

	if startRec["event"] != "start" {
		t.Errorf("start event = %v, want start", startRec["event"])
	}
	if _, hasStatus := startRec["status"]; hasStatus {
		t.Errorf("start event should not include status field, got %v", startRec["status"])
	}
	if finishRec["event"] != "finish" || finishRec["status"] != "true" {
		t.Errorf("finish record = (event=%v, status=%v), want (finish, true)", finishRec["event"], finishRec["status"])
	}
}
