package sat

import "time"

// EventKind identifies the type of search event emitted by the solver.
type EventKind uint8

const (
	// EventStart is emitted when Solve begins, before the first search loop.
	EventStart EventKind = iota

	// EventProgress is emitted periodically during search.
	EventProgress

	// EventRestart is emitted when search backtracks to root for a restart.
	EventRestart

	// EventReduceDB is emitted after ReduceDB compacts the learnt clause database.
	EventReduceDB

	// EventFinish is emitted when Solve completes.
	EventFinish
)

// String returns a short canonical name for the event kind.
func (k EventKind) String() string {
	switch k {
	case EventStart:
		return "start"
	case EventProgress:
		return "progress"
	case EventRestart:
		return "restart"
	case EventReduceDB:
		return "reduce_db"
	case EventFinish:
		return "finish"
	default:
		return "unknown"
	}
}

// SearchEvent is a format-free snapshot of solver state emitted during search.
type SearchEvent struct {
	Kind             EventKind
	Status           LBool // set on EventFinish; Unknown on intermediate events
	Elapsed          time.Duration
	Variables        int
	Constraints      int
	Locals           int
	Cores            int
	Conflicts        uint64
	Propagations     uint64
	Restarts         uint64
	MeanCoreLBD      float64 // 0 when Cores == 0
	AvgConflictLevel float64 // EMA of conflict decision levels
}
