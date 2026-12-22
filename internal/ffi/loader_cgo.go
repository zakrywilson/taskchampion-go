//go:build taskchampion_cgo_static

package ffi

/*
#cgo CFLAGS: -I${SRCDIR}/../../include
#cgo linux LDFLAGS: -ldl -lpthread -lm -lgcc_s
#cgo darwin LDFLAGS: -framework Security -framework CoreFoundation -framework SystemConfiguration -liconv -lresolv -lc++
#cgo windows LDFLAGS: -lws2_32 -luserenv -lbcrypt -lntdll
#include "taskchampion_ffi.h"
*/
import "C"

import "unsafe"

type cgoDriver struct{}

// Load verifies the statically linked taskchampion-ffi ABI version and returns
// the cgo-backed Driver. explicitPath is ignored for static builds.
func Load(_ string) (Driver, error) {
	actual := uint32(C.tc_abi_version())
	if actual != ExpectedABIVersion {
		return nil, &ABIMismatchError{
			Expected: ExpectedABIVersion,
			Actual:   actual,
			Path:     "<static>",
		}
	}
	return &cgoDriver{}, nil
}

func copyAndFreeC(ptr *C.uint8_t, length C.uintptr_t) []byte {
	if ptr == nil {
		return nil
	}
	defer C.tc_buffer_free(ptr, length)
	if length == 0 {
		return []byte{}
	}
	return C.GoBytes(unsafe.Pointer(ptr), C.int(length))
}

func cStatusError(code C.int32_t, errPtr *C.uint8_t, errLen C.uintptr_t) error {
	msgBytes := copyAndFreeC(errPtr, errLen)
	if int32(code) == StatusOK {
		return nil
	}
	return &StatusError{
		Code:    int32(code),
		Message: string(msgBytes),
	}
}

func cBytesPtr(b []byte) (*C.uint8_t, C.uintptr_t) {
	if len(b) == 0 {
		return nil, 0
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0])), C.uintptr_t(len(b))
}

func cBool(b bool) C.uint8_t {
	if b {
		return 1
	}
	return 0
}

func (d *cgoDriver) ABIVersion() uint32 {
	return uint32(C.tc_abi_version())
}

func (d *cgoDriver) VersionInfo() ([]byte, error) {
	var outPtr, errPtr *C.uint8_t
	var outLen, errLen C.uintptr_t
	rc := C.tc_version_info(&outPtr, &outLen, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		copyAndFreeC(outPtr, outLen)
		return nil, err
	}
	return copyAndFreeC(outPtr, outLen), nil
}

func (d *cgoDriver) ReplicaOpenOnDisk(dir string, accessMode int32, createIfMissing bool) (uint64, error) {
	b := []byte(dir)
	dirPtr, dirLen := cBytesPtr(b)
	var handle C.uint64_t
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_open_on_disk(dirPtr, dirLen, C.int32_t(accessMode), cBool(createIfMissing), &handle, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		return 0, err
	}
	return uint64(handle), nil
}

func (d *cgoDriver) ReplicaOpenInMemory() (uint64, error) {
	var handle C.uint64_t
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_open_in_memory(&handle, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		return 0, err
	}
	return uint64(handle), nil
}

func (d *cgoDriver) ReplicaClose(handle uint64) error {
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_close(C.uint64_t(handle), &errPtr, &errLen)
	return cStatusError(rc, errPtr, errLen)
}

func (d *cgoDriver) ReplicaCancel(handle uint64, opID uint64) int32 {
	return int32(C.tc_replica_cancel(C.uint64_t(handle), C.uint64_t(opID)))
}

func (d *cgoDriver) ReplicaAllTasks(handle uint64) ([]byte, error) {
	var outPtr, errPtr *C.uint8_t
	var outLen, errLen C.uintptr_t
	rc := C.tc_replica_all_tasks(C.uint64_t(handle), &outPtr, &outLen, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		copyAndFreeC(outPtr, outLen)
		return nil, err
	}
	return copyAndFreeC(outPtr, outLen), nil
}

func (d *cgoDriver) ReplicaAllTaskUUIDs(handle uint64) ([]byte, error) {
	var outPtr, errPtr *C.uint8_t
	var outLen, errLen C.uintptr_t
	rc := C.tc_replica_all_task_uuids(C.uint64_t(handle), &outPtr, &outLen, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		copyAndFreeC(outPtr, outLen)
		return nil, err
	}
	return copyAndFreeC(outPtr, outLen), nil
}

func (d *cgoDriver) ReplicaGetTaskData(handle uint64, uuid string) ([]byte, error) {
	b := []byte(uuid)
	uuidPtr, uuidLen := cBytesPtr(b)
	var outPtr, errPtr *C.uint8_t
	var outLen, errLen C.uintptr_t
	rc := C.tc_replica_get_task_data(C.uint64_t(handle), uuidPtr, uuidLen, &outPtr, &outLen, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		copyAndFreeC(outPtr, outLen)
		return nil, err
	}
	return copyAndFreeC(outPtr, outLen), nil
}

func (d *cgoDriver) ReplicaGetTaskOperations(handle uint64, uuid string) ([]byte, error) {
	b := []byte(uuid)
	uuidPtr, uuidLen := cBytesPtr(b)
	var outPtr, errPtr *C.uint8_t
	var outLen, errLen C.uintptr_t
	rc := C.tc_replica_get_task_operations(C.uint64_t(handle), uuidPtr, uuidLen, &outPtr, &outLen, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		copyAndFreeC(outPtr, outLen)
		return nil, err
	}
	return copyAndFreeC(outPtr, outLen), nil
}

func (d *cgoDriver) ReplicaWorkingSet(handle uint64) ([]byte, error) {
	var outPtr, errPtr *C.uint8_t
	var outLen, errLen C.uintptr_t
	rc := C.tc_replica_working_set(C.uint64_t(handle), &outPtr, &outLen, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		copyAndFreeC(outPtr, outLen)
		return nil, err
	}
	return copyAndFreeC(outPtr, outLen), nil
}

func (d *cgoDriver) ReplicaRebuildWorkingSet(handle uint64, renumber bool) error {
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_rebuild_working_set(C.uint64_t(handle), cBool(renumber), &errPtr, &errLen)
	return cStatusError(rc, errPtr, errLen)
}

func (d *cgoDriver) ReplicaDependencyMap(handle uint64, force bool) ([]byte, error) {
	var outPtr, errPtr *C.uint8_t
	var outLen, errLen C.uintptr_t
	rc := C.tc_replica_dependency_map(C.uint64_t(handle), cBool(force), &outPtr, &outLen, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		copyAndFreeC(outPtr, outLen)
		return nil, err
	}
	return copyAndFreeC(outPtr, outLen), nil
}

func (d *cgoDriver) ReplicaCommitOperations(handle uint64, opsJSON []byte) error {
	opsPtr, opsLen := cBytesPtr(opsJSON)
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_commit_operations(C.uint64_t(handle), opsPtr, opsLen, &errPtr, &errLen)
	return cStatusError(rc, errPtr, errLen)
}

func (d *cgoDriver) ReplicaCommitReversedOperations(handle uint64, opsJSON []byte) (bool, error) {
	opsPtr, opsLen := cBytesPtr(opsJSON)
	var committed C.uint8_t
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_commit_reversed_operations(C.uint64_t(handle), opsPtr, opsLen, &committed, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		return false, err
	}
	return committed != 0, nil
}

func (d *cgoDriver) ReplicaGetUndoOperations(handle uint64) ([]byte, error) {
	var outPtr, errPtr *C.uint8_t
	var outLen, errLen C.uintptr_t
	rc := C.tc_replica_get_undo_operations(C.uint64_t(handle), &outPtr, &outLen, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		copyAndFreeC(outPtr, outLen)
		return nil, err
	}
	return copyAndFreeC(outPtr, outLen), nil
}

func (d *cgoDriver) ReplicaNumLocalOperations(handle uint64) (uint64, error) {
	var count C.uint64_t
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_num_local_operations(C.uint64_t(handle), &count, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		return 0, err
	}
	return uint64(count), nil
}

func (d *cgoDriver) ReplicaNumUndoPoints(handle uint64) (uint64, error) {
	var count C.uint64_t
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_num_undo_points(C.uint64_t(handle), &count, &errPtr, &errLen)
	if err := cStatusError(rc, errPtr, errLen); err != nil {
		return 0, err
	}
	return uint64(count), nil
}

func (d *cgoDriver) ReplicaExpireTasks(handle uint64) error {
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_expire_tasks(C.uint64_t(handle), &errPtr, &errLen)
	return cStatusError(rc, errPtr, errLen)
}

func (d *cgoDriver) ReplicaSync(handle uint64, opID uint64, serverCfgJSON []byte, avoidSnapshots bool) error {
	cfgPtr, cfgLen := cBytesPtr(serverCfgJSON)
	var errPtr *C.uint8_t
	var errLen C.uintptr_t
	rc := C.tc_replica_sync(C.uint64_t(handle), C.uint64_t(opID), cfgPtr, cfgLen, cBool(avoidSnapshots), &errPtr, &errLen)
	return cStatusError(rc, errPtr, errLen)
}
