// Package ffi provides the low-level C-ABI transport layer over the
// taskchampion-ffi Rust library. It supports both purego (default,
// CGO_ENABLED=0) and optional static cgo linking (-tags taskchampion_cgo_static).
package ffi

import "fmt"

// ExpectedABIVersion is the C-ABI version this Go package expects from the
// taskchampion-ffi library.
const ExpectedABIVersion uint32 = 1

// Status codes matching rust/src/abi.rs and include/taskchampion_ffi.h.
const (
	StatusOK              int32 = 0
	StatusInvalidArgument int32 = 1
	StatusInvalidHandle   int32 = 2
	StatusClosed          int32 = 3
	StatusNotFound        int32 = 4
	StatusStorage         int32 = 5
	StatusSync            int32 = 6
	StatusServer          int32 = 7
	StatusUnsupported     int32 = 8
	StatusCancelled       int32 = 9
	StatusSerialization   int32 = 10
	StatusInternal        int32 = 11
	StatusPanic           int32 = 12
)

// Access mode constants matching rust/src/abi.rs.
const (
	AccessModeReadWrite int32 = 0
	AccessModeReadOnly  int32 = 1
)

// StatusError represents a non-OK status code and message returned by the
// Rust C-ABI shim.
type StatusError struct {
	Code    int32
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("taskchampion ffi error (code %d)", e.Code)
	}
	return fmt.Sprintf("taskchampion ffi error (code %d): %s", e.Code, e.Message)
}

// ABIMismatchError is returned when the loaded library's tc_abi_version() does
// not match ExpectedABIVersion.
type ABIMismatchError struct {
	Expected uint32
	Actual   uint32
	Path     string
}

func (e *ABIMismatchError) Error() string {
	return fmt.Sprintf("taskchampion ffi ABI mismatch for %q: expected version %d, got %d", e.Path, e.Expected, e.Actual)
}

// Driver abstracts every C-ABI call so purego and static cgo backends share
// identical semantics.
type Driver interface {
	ABIVersion() uint32
	VersionInfo() ([]byte, error)

	ReplicaOpenOnDisk(dir string, accessMode int32, createIfMissing bool) (uint64, error)
	ReplicaOpenInMemory() (uint64, error)
	ReplicaClose(handle uint64) error
	ReplicaCancel(handle uint64, opID uint64) int32

	ReplicaAllTasks(handle uint64) ([]byte, error)
	ReplicaAllTaskUUIDs(handle uint64) ([]byte, error)
	ReplicaGetTaskData(handle uint64, uuid string) ([]byte, error)
	ReplicaGetTaskOperations(handle uint64, uuid string) ([]byte, error)

	ReplicaWorkingSet(handle uint64) ([]byte, error)
	ReplicaRebuildWorkingSet(handle uint64, renumber bool) error
	ReplicaDependencyMap(handle uint64, force bool) ([]byte, error)

	ReplicaCommitOperations(handle uint64, opsJSON []byte) error
	ReplicaCommitReversedOperations(handle uint64, opsJSON []byte) (bool, error)
	ReplicaGetUndoOperations(handle uint64) ([]byte, error)
	ReplicaNumLocalOperations(handle uint64) (uint64, error)
	ReplicaNumUndoPoints(handle uint64) (uint64, error)
	ReplicaExpireTasks(handle uint64) error

	ReplicaSync(handle uint64, opID uint64, serverCfgJSON []byte, avoidSnapshots bool) error
}

// ErrLibraryNotFound is returned when no loadable taskchampion_ffi shared
// library can be found in any configured search location.
type ErrLibraryNotFound struct {
	Searched []string
	LastErr  error
}

func (e *ErrLibraryNotFound) Error() string {
	if e.LastErr != nil {
		return fmt.Sprintf("taskchampion ffi library not found (searched %v): %v", e.Searched, e.LastErr)
	}
	return fmt.Sprintf("taskchampion ffi library not found (searched %v)", e.Searched)
}

func (e *ErrLibraryNotFound) Unwrap() error {
	return e.LastErr
}
