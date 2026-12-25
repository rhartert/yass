package parsers

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/rhartert/yass/sat"
)

type instance struct {
	Variables int
	Clauses   [][]sat.Literal
}

func (i *instance) AddVariable() int {
	i.Variables++
	return i.Variables - 1
}

func (i *instance) AddClause(tmpClause []sat.Literal) error {
	clause := make([]sat.Literal, len(tmpClause))
	copy(clause, tmpClause)
	i.Clauses = append(i.Clauses, clause)
	return nil
}

var want = instance{
	Variables: 3,
	Clauses: [][]sat.Literal{
		{0, 2, 4},
		{0, 2, 5},
		{0, 3, 4},
		{1, 2, 4},
		{1, 3, 4},
		{1, 2, 5},
		{0, 3, 5},
		{1, 3, 5},
	},
}

func TestParseDIMACS_cnf(t *testing.T) {
	got := instance{}
	gotErr := LoadDIMACS("testdata/test_instance.cnf", false, &got)

	if gotErr != nil {
		t.Errorf("ParseDIMACS(): want no error, got %s", gotErr)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ParseDIMACS(): mismatch (+want, -got):\n%s", diff)
	}
}

func TestParseDIMACS_gzip(t *testing.T) {
	got := instance{}
	gotErr := LoadDIMACS("testdata/test_instance.cnf.gz", true, &got)

	if gotErr != nil {
		t.Errorf("ParseDIMACS(): want no error, got %s", gotErr)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ParseDIMACS(): mismatch (+want, -got):\n%s", diff)
	}
}

func TestParseDIMACS_noFile(t *testing.T) {
	got := instance{}
	gotErr := LoadDIMACS("", false, &got)

	if gotErr == nil {
		t.Errorf("ParseDIMACS(): want error, got none")
	}
}

func TestParseDIMACS_gzip_notGzipFile(t *testing.T) {
	got := instance{}
	gotErr := LoadDIMACS("testdata/test_instance.cnf", true, &got)

	if gotErr == nil {
		t.Errorf("ParseDIMACS(): want error, got none")
	}
}

type failingSolver struct {
	err error
}

func (f *failingSolver) AddVariable() int              { return 0 }
func (f *failingSolver) AddClause([]sat.Literal) error { return f.err }

func TestLoadDIMACS_PropagatesAddClauseError(t *testing.T) {
	wantErr := errors.New("boom")
	gotErr := LoadDIMACS("testdata/test_instance.cnf", false, &failingSolver{err: wantErr})
	if !errors.Is(gotErr, wantErr) {
		t.Fatalf("LoadDIMACS() error = %v, want %v", gotErr, wantErr)
	}
}

func TestLoadDIMACS_VariableOutOfRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oob.cnf")
	content := "p cnf 2 1\n1 3 0\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	s := sat.NewDefaultSolver()
	if err := LoadDIMACS(path, false, s); err == nil {
		t.Fatalf("LoadDIMACS() = nil, want out-of-range error")
	}
}

func TestLoadDIMACS_NonCNFHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not_cnf.cnf")
	content := "p wcnf 2 1\n1 2 0\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	if err := LoadDIMACS(path, false, &instance{}); err == nil {
		t.Fatalf("LoadDIMACS() = nil, want non-CNF error")
	}
}

func TestReadModels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.models")
	content := "c comment\n1 -2 3 0\n-1 2 -3 0\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	got, err := ReadModels(path)
	if err != nil {
		t.Fatalf("ReadModels() unexpected error: %v", err)
	}
	want := [][]bool{
		{true, false, true},
		{false, true, false},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("ReadModels() mismatch (-want +got):\n%s", diff)
	}
}
