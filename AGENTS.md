# AGENTS.md

Guidance for coding agents working in **YASS (Yet Another SAT Solver)** (`github.com/rhartert/yass`).

## Repository Layout

| Path | Role |
| :--- | :--- |
| `sat/` | Core CDCL SAT solver library (search, propagation, conflict analysis, clause database, variable ordering, literals). |
| `parsers/` | DIMACS CNF (plain and gzip) and `.models` file loaders wrapping `github.com/rhartert/dimacs`. |
| `main.go` | CLI entry point for solving a single DIMACS CNF instance with flags (`-timeout`, `-max_conflicts`, `-phase`, `-gzip`, profiling). |
| `yass_test.go` | End-to-end AllSAT test runner over `testdata/`. |
| `testdata/uf20-91/` | 1,000 small 20-var random 3-SAT instances with precomputed `.models` (~0.5s total). |
| `testdata/sat-race-2006/` | 5 large industrial UNSAT benchmarks (multi-MB, slow—can exceed 15s). |

## Build, Lint & Test Commands

Run these before considering any change complete:

```bash
# Build all packages
go build ./...

# Lint & static analysis (configured in .golangci.yml)
golangci-lint run ./...
go vet ./...

# Fast unit & parser tests (with race detector)
go test -race ./sat ./parsers

# Fast end-to-end tests (~0.5s for all 1,000 uf20-91 instances)
go test -run 'TestSolveAll/uf20-' .
```

> **Caution:** Do **not** run unbounded `go test .` or `go test ./...` unless you intentionally want to run the 5 heavy `testdata/sat-race-2006` benchmarks (pass `-timeout` or filter with `-run 'TestSolveAll/uf20-'` for fast feedback).

## Performance & Memory Discipline

- **Protect hot paths:** Unit propagation, conflict analysis, LBD computation, backtracking, variable selection, and clause creation dominate runtime—avoid unnecessary heap allocations, extra passes, and pointer chasing in the search loop.
- **Reuse scratch storage:** Prefer solver-owned reusable scratch buffers and `O(1)`-resettable sets over per-call temporary slice or map allocations inside search and clause-loading loops.
- **Compact clause storage:** Keep clause representations compact and exact-sized; avoid allocating clause storage for clauses that are discarded, satisfied, empty, or unit.
- **Measure before assuming:** Verify performance-sensitive refactors with benchmarks or profiles rather than guessing.

## Testing & Verification Guidelines

- **Bug fixes:** Write a targeted regression test that reproduces the bug *before* applying the fix, verify it fails, then apply the fix and verify all tests pass.
- **Refactor-resilient tests:** Prefer black-box behavioral tests (public `sat` API, independent model verification against the raw input CNF, differential/property tests against a brute-force oracle, structured SAT/UNSAT problem families) over brittle tests tied to private fields.
- **SAT soundness:** Always validate returned models directly against the original, unmodified clauses—not just against precomputed `.models` files.

## Go Conventions & Repo Hygiene

- Keep all code `gofmt`-formatted and passing `golangci-lint run ./...` with zero warnings.
- Keep public API boundaries clean: do not mutate caller-owned slices passed into public functions, and keep internal solver helpers unexported.
- In library packages (`sat/`, `parsers/`), return errors or booleans instead of calling `log.Fatal*` (which terminates callers and test binaries).
- Keep commits small, focused, and atomic. Never commit profiling outputs (`cpuprof`, `memprof`), temporary `.cnf` files, or unrelated `go.mod` edits.
