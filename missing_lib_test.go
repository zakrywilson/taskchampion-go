//go:build !taskchampion_cgo_static

package taskchampion_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zakrywilson/taskchampion-go"
)

func TestOpenInMemory_MissingLibrary(t *testing.T) {
	const path = "/nonexistent/path/libtaskchampion_ffi.so"
	_, err := taskchampion.OpenInMemory(context.Background(), taskchampion.WithLibraryPath(path))
	if !errors.Is(err, taskchampion.ErrLibraryNotFound) {
		t.Fatalf("OpenInMemory(WithLibraryPath(%q)) error = %v, want %v", path, err, taskchampion.ErrLibraryNotFound)
	}
}
