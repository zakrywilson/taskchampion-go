package ffi

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// EnvLibraryPath overrides the default shared library discovery order.
const EnvLibraryPath = "TASKCHAMPION_FFI_LIB"

// DefaultLibraryName returns the platform-conventional shared library filename.
func DefaultLibraryName() string {
	switch runtime.GOOS {
	case "darwin":
		return "libtaskchampion_ffi.dylib"
	case "windows":
		return "taskchampion_ffi.dll"
	default:
		return "libtaskchampion_ffi.so"
	}
}

// CandidateLibraryPaths returns the ordered list of library paths to try.
//
// Search order:
//  1. explicitPath (if non-empty)
//  2. TASKCHAMPION_FFI_LIB environment variable (if set)
//  3. executable directory (<exe_dir>/<libname>)
//  4. user cache directory (<cache_dir>/taskchampion-go/abi-v<N>/<libname>)
//  5. OS default dynamic loader search (<libname>)
func CandidateLibraryPaths(explicitPath string) []string {
	if explicitPath != "" {
		return []string{explicitPath}
	}

	var candidates []string
	seen := make(map[string]struct{})
	add := func(p string) {
		if p == "" {
			return
		}
		if _, exists := seen[p]; exists {
			return
		}
		seen[p] = struct{}{}
		candidates = append(candidates, p)
	}

	if env := os.Getenv(EnvLibraryPath); env != "" {
		add(env)
	}

	libName := DefaultLibraryName()

	if exe, err := os.Executable(); err == nil {
		add(filepath.Join(filepath.Dir(exe), libName))
	}

	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		add(filepath.Join(cacheDir, "taskchampion-go", fmt.Sprintf("abi-v%d", ExpectedABIVersion), libName))
	}

	add(libName)
	return candidates
}
