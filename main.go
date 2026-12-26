package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"runtime/pprof"
	"time"

	"github.com/rhartert/yass/parsers"
	"github.com/rhartert/yass/sat"
)

var flagCPUProfile = flag.Bool(
	"cpuprof",
	false,
	"save pprof CPU profile in cpuprof",
)

var flagMemProfile = flag.Bool(
	"memprof",
	false,
	"save pprof memory profile in memprof",
)

var flagMaxConflict = flag.Int64(
	"max_conflicts",
	-1,
	"maximum number of conflicts allowed to solve the problem (-1 = no maximum)",
)

var flagTimeout = flag.Duration(
	"timeout",
	-1,
	"search timeout (-1 = no timeout)",
)

var flagPhaseSaving = flag.Bool(
	"phase",
	false,
	"enable phase saving in search strategy",
)

var flagGzipInput = flag.Bool(
	"gzip",
	false,
	"gzipped input DIMACS file",
)

var flagLogFormat = flag.String(
	"log",
	"table",
	"search log format: table, json, or none",
)

func parseConfig() (*config, error) {
	flag.Parse()

	if flag.NArg() == 0 || flag.Arg(0) == "" {
		return nil, fmt.Errorf("missing instance file")
	}
	switch *flagLogFormat {
	case "table", "json", "none":
	default:
		return nil, fmt.Errorf("invalid log format %q: must be table, json, or none", *flagLogFormat)
	}
	return &config{
		instanceFile: flag.Arg(0),
		gzippedFile:  *flagGzipInput,
		memProfile:   *flagMemProfile,
		cpuProfile:   *flagCPUProfile,
		maxConflicts: *flagMaxConflict,
		timeout:      *flagTimeout,
		phaseSaving:  *flagPhaseSaving,
		logFormat:    *flagLogFormat,
	}, nil
}

type config struct {
	instanceFile string
	gzippedFile  bool
	memProfile   bool
	cpuProfile   bool
	maxConflicts int64
	timeout      time.Duration
	phaseSaving  bool
	logFormat    string
}

const statsHeader = `c
c -------------------------------------------------------------------
c         time  #conflict     #local      #core   core-lbd     clevel
c -------------------------------------------------------------------`

func newTableEventHandler(w io.Writer) func(sat.SearchEvent) {
	rowCount := 0
	return func(ev sat.SearchEvent) {
		if ev.Kind == sat.EventStart {
			_, _ = fmt.Fprintf(w, "c variables: %d\n", ev.Variables)
			_, _ = fmt.Fprintf(w, "c clauses:   %d\n", ev.Constraints)
			return
		}

		if rowCount%20 == 0 {
			_, _ = fmt.Fprintln(w, statsHeader)
		}
		rowCount++

		marker := " "
		switch ev.Kind {
		case sat.EventReduceDB:
			marker = "C"
		case sat.EventRestart:
			marker = "R"
		}

		var clevelPct float64
		if ev.Variables > 0 {
			clevelPct = ev.AvgConflictLevel * 100 / float64(ev.Variables)
		}

		_, _ = fmt.Fprintf(
			w,
			"c %s %9.2fs %10d %10d %10d %10.2f %9.2f%%\n",
			marker,
			ev.Elapsed.Seconds(),
			ev.Conflicts,
			ev.Locals,
			ev.Cores,
			ev.MeanCoreLBD,
			clevelPct,
		)
	}
}

func newJSONEventHandler(logger *slog.Logger) func(sat.SearchEvent) {
	return func(ev sat.SearchEvent) {
		attrs := []any{
			"event", ev.Kind.String(),
			"elapsed_s", ev.Elapsed.Seconds(),
			"variables", ev.Variables,
			"constraints", ev.Constraints,
			"locals", ev.Locals,
			"cores", ev.Cores,
			"conflicts", ev.Conflicts,
			"propagations", ev.Propagations,
			"restarts", ev.Restarts,
			"mean_core_lbd", ev.MeanCoreLBD,
			"avg_conflict_level", ev.AvgConflictLevel,
		}
		if ev.Kind == sat.EventFinish {
			attrs = append(attrs, "status", ev.Status.String())
		}
		logger.Info("search_event", attrs...)
	}
}

func solverOptions(cfg *config, out io.Writer, jsonLogger *slog.Logger) sat.Options {
	options := sat.DefaultOptions
	options.PhaseSaving = cfg.phaseSaving
	if cfg.maxConflicts >= 0 {
		options.MaxConflicts = cfg.maxConflicts
	}
	if cfg.timeout >= 0 {
		options.Timeout = cfg.timeout
	}
	switch cfg.logFormat {
	case "table":
		options.OnEvent = newTableEventHandler(out)
	case "json":
		options.OnEvent = newJSONEventHandler(jsonLogger)
	}
	return options
}

func run(cfg *config) error {
	var jsonLogger *slog.Logger
	if cfg.logFormat == "json" {
		jsonLogger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}

	s := sat.NewSolver(solverOptions(cfg, os.Stdout, jsonLogger))

	tRead := time.Now()
	if err := parsers.LoadDIMACS(cfg.instanceFile, cfg.gzippedFile, s); err != nil {
		return fmt.Errorf("could not load instance: %w", err)
	}

	tSolve := time.Now()
	status := s.Solve()
	tCompleted := time.Now()

	stats := s.Statistics
	readDur := tSolve.Sub(tRead).Seconds()
	solveDur := tCompleted.Sub(tSolve).Seconds()
	var propagationsFreq, conflictsFreq float64
	if solveDur > 0 {
		propagationsFreq = float64(stats.Propagations) / solveDur
		conflictsFreq = float64(stats.Conflicts) / solveDur
	}

	if jsonLogger != nil {
		jsonLogger.Info(
			"summary",
			"read_s", readDur,
			"solve_s", solveDur,
			"conflicts", stats.Conflicts,
			"conflicts_per_s", conflictsFreq,
			"propagations", stats.Propagations,
			"propagations_m_per_s", propagationsFreq/1e6,
			"status", status.String(),
		)
		return nil
	}

	fmt.Printf("c\n")
	fmt.Printf("c read time:    %.3f sec\n", readDur)
	fmt.Printf("c solve time:   %.3f sec\n", solveDur)
	fmt.Printf("c conflicts:    %d (%.2f /sec)\n", stats.Conflicts, conflictsFreq)
	fmt.Printf("c propagations: %d (%.2f M/sec)\n", stats.Propagations, propagationsFreq/1e6)
	fmt.Printf("c status:       %s\n", status.String())

	return nil
}

func runWithProfiles(cfg *config) (retErr error) {
	if cfg.cpuProfile {
		f, err := os.Create("cpuprof")
		if err != nil {
			return err
		}
		defer func() {
			if err := f.Close(); err != nil && retErr == nil {
				retErr = err
			}
		}()
		if err := pprof.StartCPUProfile(f); err != nil {
			return err
		}
		defer pprof.StopCPUProfile()
	}

	if err := run(cfg); err != nil {
		return err
	}

	if cfg.memProfile {
		f, err := os.Create("memprof")
		if err != nil {
			return err
		}
		if err := pprof.WriteHeapProfile(f); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}

	return nil
}

func main() {
	cfg, err := parseConfig()
	if err != nil {
		log.Fatal(err)
	}
	if err := runWithProfiles(cfg); err != nil {
		log.Fatal(err)
	}
}
