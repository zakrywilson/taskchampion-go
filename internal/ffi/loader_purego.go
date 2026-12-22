//go:build !taskchampion_cgo_static

package ffi

import (
	"fmt"
	"runtime"
	"unsafe"
)

type puregoDriver struct {
	handle uintptr
	path   string

	abiVersion               func() uint32
	bufferFree               func(ptr *byte, length uintptr)
	versionInfo              func(outPtr **byte, outLen *uintptr, errPtr **byte, errLen *uintptr) int32
	replicaOpenOnDisk        func(dirPtr *byte, dirLen uintptr, accessMode int32, createIfMissing uint8, outHandle *uint64, errPtr **byte, errLen *uintptr) int32
	replicaOpenInMemory      func(outHandle *uint64, errPtr **byte, errLen *uintptr) int32
	replicaClose             func(handle uint64, errPtr **byte, errLen *uintptr) int32
	replicaCancel            func(handle uint64, opID uint64) int32
	replicaAllTasks          func(handle uint64, outPtr **byte, outLen *uintptr, errPtr **byte, errLen *uintptr) int32
	replicaAllTaskUUIDs      func(handle uint64, outPtr **byte, outLen *uintptr, errPtr **byte, errLen *uintptr) int32
	replicaGetTaskData       func(handle uint64, uuidPtr *byte, uuidLen uintptr, outPtr **byte, outLen *uintptr, errPtr **byte, errLen *uintptr) int32
	replicaGetTaskOperations func(handle uint64, uuidPtr *byte, uuidLen uintptr, outPtr **byte, outLen *uintptr, errPtr **byte, errLen *uintptr) int32
	replicaWorkingSet        func(handle uint64, outPtr **byte, outLen *uintptr, errPtr **byte, errLen *uintptr) int32
	replicaRebuildWorkingSet func(handle uint64, renumber uint8, errPtr **byte, errLen *uintptr) int32
	replicaDependencyMap     func(handle uint64, force uint8, outPtr **byte, outLen *uintptr, errPtr **byte, errLen *uintptr) int32
	replicaCommitOps         func(handle uint64, opsPtr *byte, opsLen uintptr, errPtr **byte, errLen *uintptr) int32
	replicaCommitReversedOps func(handle uint64, opsPtr *byte, opsLen uintptr, outCommitted *uint8, errPtr **byte, errLen *uintptr) int32
	replicaGetUndoOps        func(handle uint64, outPtr **byte, outLen *uintptr, errPtr **byte, errLen *uintptr) int32
	replicaNumLocalOps       func(handle uint64, outCount *uint64, errPtr **byte, errLen *uintptr) int32
	replicaNumUndoPoints     func(handle uint64, outCount *uint64, errPtr **byte, errLen *uintptr) int32
	replicaExpireTasks       func(handle uint64, errPtr **byte, errLen *uintptr) int32
	replicaSync              func(handle uint64, opID uint64, cfgPtr *byte, cfgLen uintptr, avoidSnapshots uint8, errPtr **byte, errLen *uintptr) int32
}

// Load opens the taskchampion_ffi shared library using purego, binds all C-ABI
// symbols, and verifies the ABI version handshake.
func Load(explicitPath string) (Driver, error) {
	candidates := CandidateLibraryPaths(explicitPath)
	var lastErr error
	for _, candidate := range candidates {
		handle, err := openLibrary(candidate)
		if err != nil {
			lastErr = err
			continue
		}
		drv, err := bindPuregoDriver(handle, candidate)
		if err != nil {
			return nil, err
		}
		return drv, nil
	}
	return nil, &ErrLibraryNotFound{
		Searched: candidates,
		LastErr:  lastErr,
	}
}

func bindPuregoDriver(handle uintptr, path string) (*puregoDriver, error) {
	d := &puregoDriver{handle: handle, path: path}
	registerFunc(&d.abiVersion, handle, "tc_abi_version")
	actual := d.abiVersion()
	if actual != ExpectedABIVersion {
		return nil, &ABIMismatchError{
			Expected: ExpectedABIVersion,
			Actual:   actual,
			Path:     path,
		}
	}

	registerFunc(&d.bufferFree, handle, "tc_buffer_free")
	registerFunc(&d.versionInfo, handle, "tc_version_info")
	registerFunc(&d.replicaOpenOnDisk, handle, "tc_replica_open_on_disk")
	registerFunc(&d.replicaOpenInMemory, handle, "tc_replica_open_in_memory")
	registerFunc(&d.replicaClose, handle, "tc_replica_close")
	registerFunc(&d.replicaCancel, handle, "tc_replica_cancel")
	registerFunc(&d.replicaAllTasks, handle, "tc_replica_all_tasks")
	registerFunc(&d.replicaAllTaskUUIDs, handle, "tc_replica_all_task_uuids")
	registerFunc(&d.replicaGetTaskData, handle, "tc_replica_get_task_data")
	registerFunc(&d.replicaGetTaskOperations, handle, "tc_replica_get_task_operations")
	registerFunc(&d.replicaWorkingSet, handle, "tc_replica_working_set")
	registerFunc(&d.replicaRebuildWorkingSet, handle, "tc_replica_rebuild_working_set")
	registerFunc(&d.replicaDependencyMap, handle, "tc_replica_dependency_map")
	registerFunc(&d.replicaCommitOps, handle, "tc_replica_commit_operations")
	registerFunc(&d.replicaCommitReversedOps, handle, "tc_replica_commit_reversed_operations")
	registerFunc(&d.replicaGetUndoOps, handle, "tc_replica_get_undo_operations")
	registerFunc(&d.replicaNumLocalOps, handle, "tc_replica_num_local_operations")
	registerFunc(&d.replicaNumUndoPoints, handle, "tc_replica_num_undo_points")
	registerFunc(&d.replicaExpireTasks, handle, "tc_replica_expire_tasks")
	registerFunc(&d.replicaSync, handle, "tc_replica_sync")
	return d, nil
}

func (d *puregoDriver) copyAndFree(ptr *byte, length uintptr) []byte {
	if ptr == nil {
		return nil
	}
	defer d.bufferFree(ptr, length)
	if length == 0 {
		return []byte{}
	}
	out := make([]byte, int(length))
	copy(out, unsafe.Slice(ptr, int(length)))
	return out
}

func (d *puregoDriver) toError(code int32, errPtr *byte, errLen uintptr) error {
	msgBytes := d.copyAndFree(errPtr, errLen)
	if code == StatusOK {
		return nil
	}
	return &StatusError{
		Code:    code,
		Message: string(msgBytes),
	}
}

func slicePtrLen(b []byte) (*byte, uintptr) {
	if len(b) == 0 {
		return nil, 0
	}
	return unsafe.SliceData(b), uintptr(len(b))
}

func boolU8(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

func (d *puregoDriver) ABIVersion() uint32 {
	return d.abiVersion()
}

func (d *puregoDriver) VersionInfo() ([]byte, error) {
	var outPtr, errPtr *byte
	var outLen, errLen uintptr
	rc := d.versionInfo(&outPtr, &outLen, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		d.copyAndFree(outPtr, outLen)
		return nil, err
	}
	return d.copyAndFree(outPtr, outLen), nil
}

func (d *puregoDriver) ReplicaOpenOnDisk(dir string, accessMode int32, createIfMissing bool) (uint64, error) {
	dirBytes := []byte(dir)
	dirPtr, dirLen := slicePtrLen(dirBytes)
	var handle uint64
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaOpenOnDisk(dirPtr, dirLen, accessMode, boolU8(createIfMissing), &handle, &errPtr, &errLen)
	runtime.KeepAlive(dirBytes)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		return 0, err
	}
	return handle, nil
}

func (d *puregoDriver) ReplicaOpenInMemory() (uint64, error) {
	var handle uint64
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaOpenInMemory(&handle, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		return 0, err
	}
	return handle, nil
}

func (d *puregoDriver) ReplicaClose(handle uint64) error {
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaClose(handle, &errPtr, &errLen)
	return d.toError(rc, errPtr, errLen)
}

func (d *puregoDriver) ReplicaCancel(handle uint64, opID uint64) int32 {
	return d.replicaCancel(handle, opID)
}

func (d *puregoDriver) ReplicaAllTasks(handle uint64) ([]byte, error) {
	var outPtr, errPtr *byte
	var outLen, errLen uintptr
	rc := d.replicaAllTasks(handle, &outPtr, &outLen, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		d.copyAndFree(outPtr, outLen)
		return nil, err
	}
	return d.copyAndFree(outPtr, outLen), nil
}

func (d *puregoDriver) ReplicaAllTaskUUIDs(handle uint64) ([]byte, error) {
	var outPtr, errPtr *byte
	var outLen, errLen uintptr
	rc := d.replicaAllTaskUUIDs(handle, &outPtr, &outLen, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		d.copyAndFree(outPtr, outLen)
		return nil, err
	}
	return d.copyAndFree(outPtr, outLen), nil
}

func (d *puregoDriver) ReplicaGetTaskData(handle uint64, uuid string) ([]byte, error) {
	uuidBytes := []byte(uuid)
	uuidPtr, uuidLen := slicePtrLen(uuidBytes)
	var outPtr, errPtr *byte
	var outLen, errLen uintptr
	rc := d.replicaGetTaskData(handle, uuidPtr, uuidLen, &outPtr, &outLen, &errPtr, &errLen)
	runtime.KeepAlive(uuidBytes)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		d.copyAndFree(outPtr, outLen)
		return nil, err
	}
	return d.copyAndFree(outPtr, outLen), nil
}

func (d *puregoDriver) ReplicaGetTaskOperations(handle uint64, uuid string) ([]byte, error) {
	uuidBytes := []byte(uuid)
	uuidPtr, uuidLen := slicePtrLen(uuidBytes)
	var outPtr, errPtr *byte
	var outLen, errLen uintptr
	rc := d.replicaGetTaskOperations(handle, uuidPtr, uuidLen, &outPtr, &outLen, &errPtr, &errLen)
	runtime.KeepAlive(uuidBytes)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		d.copyAndFree(outPtr, outLen)
		return nil, err
	}
	return d.copyAndFree(outPtr, outLen), nil
}

func (d *puregoDriver) ReplicaWorkingSet(handle uint64) ([]byte, error) {
	var outPtr, errPtr *byte
	var outLen, errLen uintptr
	rc := d.replicaWorkingSet(handle, &outPtr, &outLen, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		d.copyAndFree(outPtr, outLen)
		return nil, err
	}
	return d.copyAndFree(outPtr, outLen), nil
}

func (d *puregoDriver) ReplicaRebuildWorkingSet(handle uint64, renumber bool) error {
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaRebuildWorkingSet(handle, boolU8(renumber), &errPtr, &errLen)
	return d.toError(rc, errPtr, errLen)
}

func (d *puregoDriver) ReplicaDependencyMap(handle uint64, force bool) ([]byte, error) {
	var outPtr, errPtr *byte
	var outLen, errLen uintptr
	rc := d.replicaDependencyMap(handle, boolU8(force), &outPtr, &outLen, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		d.copyAndFree(outPtr, outLen)
		return nil, err
	}
	return d.copyAndFree(outPtr, outLen), nil
}

func (d *puregoDriver) ReplicaCommitOperations(handle uint64, opsJSON []byte) error {
	opsPtr, opsLen := slicePtrLen(opsJSON)
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaCommitOps(handle, opsPtr, opsLen, &errPtr, &errLen)
	runtime.KeepAlive(opsJSON)
	return d.toError(rc, errPtr, errLen)
}

func (d *puregoDriver) ReplicaCommitReversedOperations(handle uint64, opsJSON []byte) (bool, error) {
	opsPtr, opsLen := slicePtrLen(opsJSON)
	var committed uint8
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaCommitReversedOps(handle, opsPtr, opsLen, &committed, &errPtr, &errLen)
	runtime.KeepAlive(opsJSON)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		return false, err
	}
	return committed != 0, nil
}

func (d *puregoDriver) ReplicaGetUndoOperations(handle uint64) ([]byte, error) {
	var outPtr, errPtr *byte
	var outLen, errLen uintptr
	rc := d.replicaGetUndoOps(handle, &outPtr, &outLen, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		d.copyAndFree(outPtr, outLen)
		return nil, err
	}
	return d.copyAndFree(outPtr, outLen), nil
}

func (d *puregoDriver) ReplicaNumLocalOperations(handle uint64) (uint64, error) {
	var count uint64
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaNumLocalOps(handle, &count, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		return 0, err
	}
	return count, nil
}

func (d *puregoDriver) ReplicaNumUndoPoints(handle uint64) (uint64, error) {
	var count uint64
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaNumUndoPoints(handle, &count, &errPtr, &errLen)
	if err := d.toError(rc, errPtr, errLen); err != nil {
		return 0, err
	}
	return count, nil
}

func (d *puregoDriver) ReplicaExpireTasks(handle uint64) error {
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaExpireTasks(handle, &errPtr, &errLen)
	return d.toError(rc, errPtr, errLen)
}

func (d *puregoDriver) ReplicaSync(handle uint64, opID uint64, serverCfgJSON []byte, avoidSnapshots bool) error {
	cfgPtr, cfgLen := slicePtrLen(serverCfgJSON)
	var errPtr *byte
	var errLen uintptr
	rc := d.replicaSync(handle, opID, cfgPtr, cfgLen, boolU8(avoidSnapshots), &errPtr, &errLen)
	runtime.KeepAlive(serverCfgJSON)
	return d.toError(rc, errPtr, errLen)
}

// String implements fmt.Stringer for diagnostics.
func (d *puregoDriver) String() string {
	return fmt.Sprintf("purego(%s)", d.path)
}
