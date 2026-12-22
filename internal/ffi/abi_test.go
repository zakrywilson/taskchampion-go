package ffi

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestCandidateLibraryPaths(t *testing.T) {
	explicit := "/custom/path/libtaskchampion_ffi.so"
	got := CandidateLibraryPaths(explicit)
	if len(got) != 1 || got[0] != explicit {
		t.Fatalf("CandidateLibraryPaths(%q) = %v, want [%q]", explicit, got, explicit)
	}

	envPath := filepath.Join(t.TempDir(), DefaultLibraryName())
	t.Setenv(EnvLibraryPath, envPath)
	got = CandidateLibraryPaths("")
	if len(got) == 0 || got[0] != envPath {
		t.Fatalf("CandidateLibraryPaths(\"\")[0] = %v, want %q first", got, envPath)
	}
	wantLast := DefaultLibraryName()
	if got[len(got)-1] != wantLast {
		t.Errorf("CandidateLibraryPaths(\"\")[last] = %q, want %q", got[len(got)-1], wantLast)
	}
}

func TestABIMismatchError_Error(t *testing.T) {
	err := &ABIMismatchError{
		Expected: 1,
		Actual:   2,
		Path:     "/tmp/libtaskchampion_ffi.so",
	}
	got := err.Error()
	for _, want := range []string{"expected version 1", "got 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("ABIMismatchError.Error() = %q, want substring %q", got, want)
		}
	}
}

func TestStatusError_Error(t *testing.T) {
	err := &StatusError{Code: StatusNotFound, Message: "missing"}
	got := err.Error()
	for _, want := range []string{"missing", "4"} {
		if !strings.Contains(got, want) {
			t.Errorf("StatusError.Error() = %q, want substring %q", got, want)
		}
	}
}

func TestErrLibraryNotFound_Unwrap(t *testing.T) {
	wantErr := errors.New("dlopen failed")
	err := &ErrLibraryNotFound{
		Searched: []string{"/a", "/b"},
		LastErr:  wantErr,
	}
	got := err.Error()
	if !strings.Contains(got, "/a") {
		t.Errorf("ErrLibraryNotFound.Error() = %q, want substring %q", got, "/a")
	}
	if !errors.Is(err, wantErr) {
		t.Errorf("errors.Is(%v, %v) = false, want true", err, wantErr)
	}
}
