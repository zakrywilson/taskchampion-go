package taskchampion

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"

	"github.com/zakrywilson/taskchampion-go/internal/ffi"
)

// Replica represents a local TaskChampion task database backed by a dedicated
// Rust worker thread. All methods are safe for concurrent use by multiple
// goroutines.
type Replica struct {
	drv ffi.Driver

	mu        sync.RWMutex
	handle    uint64
	closed    bool
	closeOnce sync.Once
	closeCh   chan struct{}

	nextOpID atomic.Uint64
}

// OpenOnDisk opens an on-disk SQLite-backed Replica at dir.
func OpenOnDisk(ctx context.Context, dir string, opts ...OpenOption) (*Replica, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg := defaultOpenConfig(opts)
	drv, err := getDriver(cfg.libraryPath)
	if err != nil {
		return nil, err
	}
	handle, err := drv.ReplicaOpenOnDisk(dir, int32(cfg.accessMode), cfg.createIfMissing)
	if err != nil {
		return nil, mapFFIError(ctx, "open_on_disk", err)
	}
	return &Replica{
		drv:     drv,
		handle:  handle,
		closeCh: make(chan struct{}),
	}, nil
}

// OpenInMemory opens an ephemeral in-memory Replica.
func OpenInMemory(ctx context.Context, opts ...OpenOption) (*Replica, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg := defaultOpenConfig(opts)
	drv, err := getDriver(cfg.libraryPath)
	if err != nil {
		return nil, err
	}
	handle, err := drv.ReplicaOpenInMemory()
	if err != nil {
		return nil, mapFFIError(ctx, "open_in_memory", err)
	}
	return &Replica{
		drv:     drv,
		handle:  handle,
		closeCh: make(chan struct{}),
	}, nil
}

// Close shuts down the Replica's worker thread and releases all resources.
// Close is idempotent; subsequent calls return nil.
func (r *Replica) Close() error {
	r.closeOnce.Do(func() {
		if r.closeCh != nil {
			close(r.closeCh)
		}
	})

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	handle := r.handle
	r.handle = 0
	r.mu.Unlock()

	if handle == 0 {
		return nil
	}
	if err := r.drv.ReplicaClose(handle); err != nil {
		return mapFFIError(context.Background(), "close", err)
	}
	return nil
}

func (r *Replica) acquire(ctx context.Context) (uint64, func(), error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return 0, nil, err
		}
	}
	r.mu.RLock()
	if r.closed || r.handle == 0 {
		r.mu.RUnlock()
		return 0, nil, ErrClosed
	}
	return r.handle, r.mu.RUnlock, nil
}

// AllTaskData returns all tasks as raw TaskData snapshots keyed by UUID.
func (r *Replica) AllTaskData(ctx context.Context) (map[string]*TaskData, error) {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	raw, err := r.drv.ReplicaAllTasks(handle)
	if err != nil {
		return nil, mapFFIError(ctx, "all_task_data", err)
	}
	var wire map[string]ffi.WireTaskData
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, &Error{Op: "all_task_data", Message: err.Error()}
	}
	out := make(map[string]*TaskData, len(wire))
	for uuid, td := range wire {
		out[uuid] = newTaskData(td.UUID, td.Properties)
	}
	return out, nil
}

// AllTasks returns all tasks as high-level Task snapshots keyed by UUID.
func (r *Replica) AllTasks(ctx context.Context) (map[string]*Task, error) {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	rawTasks, err := r.drv.ReplicaAllTasks(handle)
	if err != nil {
		return nil, mapFFIError(ctx, "all_tasks", err)
	}
	rawDeps, err := r.drv.ReplicaDependencyMap(handle, false)
	if err != nil {
		return nil, mapFFIError(ctx, "all_tasks", err)
	}

	var wire map[string]ffi.WireTaskData
	if err := json.Unmarshal(rawTasks, &wire); err != nil {
		return nil, &Error{Op: "all_tasks", Message: err.Error()}
	}
	var wireDM ffi.WireDependencyMap
	if err := json.Unmarshal(rawDeps, &wireDM); err != nil {
		return nil, &Error{Op: "all_tasks", Message: err.Error()}
	}
	dm := newDependencyMap(wireDM.Dependencies, wireDM.Dependents)

	out := make(map[string]*Task, len(wire))
	for uuid, td := range wire {
		out[uuid] = newTask(newTaskData(td.UUID, td.Properties), dm)
	}
	return out, nil
}

// AllTaskUUIDs returns the UUID strings of all tasks in the replica.
func (r *Replica) AllTaskUUIDs(ctx context.Context) ([]string, error) {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	raw, err := r.drv.ReplicaAllTaskUUIDs(handle)
	if err != nil {
		return nil, mapFFIError(ctx, "all_task_uuids", err)
	}
	var uuids []string
	if err := json.Unmarshal(raw, &uuids); err != nil {
		return nil, &Error{Op: "all_task_uuids", Message: err.Error()}
	}
	return uuids, nil
}

// GetTaskData returns the raw TaskData snapshot for uuid, or (nil, ErrNotFound)
// if no task with that UUID exists.
func (r *Replica) GetTaskData(ctx context.Context, uuid string) (*TaskData, error) {
	if err := ValidateUUID(uuid); err != nil {
		return nil, err
	}
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	raw, err := r.drv.ReplicaGetTaskData(handle, uuid)
	if err != nil {
		return nil, mapFFIError(ctx, "get_task_data", err)
	}
	var wire ffi.WireTaskData
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, &Error{Op: "get_task_data", Message: err.Error()}
	}
	return newTaskData(wire.UUID, wire.Properties), nil
}

// GetTask returns the high-level Task snapshot for uuid, or (nil, ErrNotFound)
// if no task with that UUID exists.
func (r *Replica) GetTask(ctx context.Context, uuid string) (*Task, error) {
	if err := ValidateUUID(uuid); err != nil {
		return nil, err
	}
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	raw, err := r.drv.ReplicaGetTaskData(handle, uuid)
	if err != nil {
		return nil, mapFFIError(ctx, "get_task", err)
	}
	rawDeps, err := r.drv.ReplicaDependencyMap(handle, false)
	if err != nil {
		return nil, mapFFIError(ctx, "get_task", err)
	}

	var wire ffi.WireTaskData
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, &Error{Op: "get_task", Message: err.Error()}
	}
	var wireDM ffi.WireDependencyMap
	if err := json.Unmarshal(rawDeps, &wireDM); err != nil {
		return nil, &Error{Op: "get_task", Message: err.Error()}
	}
	dm := newDependencyMap(wireDM.Dependencies, wireDM.Dependents)
	return newTask(newTaskData(wire.UUID, wire.Properties), dm), nil
}

// GetTaskOperations returns all recorded operations for uuid.
func (r *Replica) GetTaskOperations(ctx context.Context, uuid string) (*Operations, error) {
	if err := ValidateUUID(uuid); err != nil {
		return nil, err
	}
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	raw, err := r.drv.ReplicaGetTaskOperations(handle, uuid)
	if err != nil {
		return nil, mapFFIError(ctx, "get_task_operations", err)
	}
	var wire []ffi.WireOperation
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, &Error{Op: "get_task_operations", Message: err.Error()}
	}
	return operationsFromWire(wire), nil
}

// WorkingSet returns an immutable snapshot of the replica's working set.
func (r *Replica) WorkingSet(ctx context.Context) (*WorkingSet, error) {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	raw, err := r.drv.ReplicaWorkingSet(handle)
	if err != nil {
		return nil, mapFFIError(ctx, "working_set", err)
	}
	var wire ffi.WireWorkingSet
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, &Error{Op: "working_set", Message: err.Error()}
	}
	return newWorkingSet(wire.Items), nil
}

// RebuildWorkingSet rebuilds the replica's working set, optionally renumbering
// existing indices.
func (r *Replica) RebuildWorkingSet(ctx context.Context, renumber bool) error {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()

	return mapFFIError(ctx, "rebuild_working_set", r.drv.ReplicaRebuildWorkingSet(handle, renumber))
}

// DependencyMap returns an immutable snapshot of pending task dependencies.
func (r *Replica) DependencyMap(ctx context.Context, force bool) (*DependencyMap, error) {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	raw, err := r.drv.ReplicaDependencyMap(handle, force)
	if err != nil {
		return nil, mapFFIError(ctx, "dependency_map", err)
	}
	var wire ffi.WireDependencyMap
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, &Error{Op: "dependency_map", Message: err.Error()}
	}
	return newDependencyMap(wire.Dependencies, wire.Dependents), nil
}

// CommitOperations commits a batch of operations to the replica.
func (r *Replica) CommitOperations(ctx context.Context, ops *Operations) error {
	if ops == nil || ops.IsEmpty() {
		return nil
	}
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()

	raw, err := json.Marshal(ops.toWireSlice())
	if err != nil {
		return &Error{Op: "commit_operations", Message: err.Error()}
	}
	return mapFFIError(ctx, "commit_operations", r.drv.ReplicaCommitOperations(handle, raw))
}

// CommitReversedOperations undoes the supplied operations (typically obtained
// from GetUndoOperations). Returns true if any operations were applied.
func (r *Replica) CommitReversedOperations(ctx context.Context, ops *Operations) (bool, error) {
	if ops == nil || ops.IsEmpty() {
		return false, nil
	}
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()

	raw, err := json.Marshal(ops.toWireSlice())
	if err != nil {
		return false, &Error{Op: "commit_reversed_operations", Message: err.Error()}
	}
	committed, err := r.drv.ReplicaCommitReversedOperations(handle, raw)
	if err != nil {
		return false, mapFFIError(ctx, "commit_reversed_operations", err)
	}
	return committed, nil
}

// Update creates an Operations batch, invokes fn, prepends an UndoPoint before
// the recorded operations (matching TaskChampion's undo model) if non-empty,
// and commits them to the replica.
func (r *Replica) Update(ctx context.Context, fn func(ops *Operations) error) error {
	if fn == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ops := NewOperations()
	if err := fn(ops); err != nil {
		return err
	}
	if ops.IsEmpty() {
		return nil
	}
	batched := NewOperations()
	batched.UndoPoint()
	batched.items = append(batched.items, ops.items...)
	return r.CommitOperations(ctx, batched)
}

// GetUndoOperations returns the operations back to and including the last undo
// point (or since the last sync if no undo point exists).
func (r *Replica) GetUndoOperations(ctx context.Context) (*Operations, error) {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	raw, err := r.drv.ReplicaGetUndoOperations(handle)
	if err != nil {
		return nil, mapFFIError(ctx, "get_undo_operations", err)
	}
	var wire []ffi.WireOperation
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, &Error{Op: "get_undo_operations", Message: err.Error()}
	}
	return operationsFromWire(wire), nil
}

// NumLocalOperations returns the number of local (unsynced) operations.
func (r *Replica) NumLocalOperations(ctx context.Context) (int, error) {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()

	count, err := r.drv.ReplicaNumLocalOperations(handle)
	if err != nil {
		return 0, mapFFIError(ctx, "num_local_operations", err)
	}
	return int(count), nil
}

// NumUndoPoints returns the number of undo points in the replica history.
func (r *Replica) NumUndoPoints(ctx context.Context) (int, error) {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()

	count, err := r.drv.ReplicaNumUndoPoints(handle)
	if err != nil {
		return 0, mapFFIError(ctx, "num_undo_points", err)
	}
	return int(count), nil
}

// ExpireTasks removes old completed and deleted tasks according to TaskChampion
// expiration rules.
func (r *Replica) ExpireTasks(ctx context.Context) error {
	handle, release, err := r.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()

	return mapFFIError(ctx, "expire_tasks", r.drv.ReplicaExpireTasks(handle))
}

// Sync synchronizes the replica with server. If ctx is cancelled while Sync is
// running, cancellation is signaled to the Rust worker via tc_replica_cancel.
func (r *Replica) Sync(ctx context.Context, server ServerConfig, opts SyncOptions) error {
	if server == nil {
		return &Error{Op: "sync", Message: "server config must not be nil", Sentinel: ErrInvalidArgument}
	}
	wireCfg, err := server.toWire()
	if err != nil {
		return &Error{Op: "sync", Message: err.Error(), Sentinel: ErrInvalidArgument}
	}
	rawCfg, err := json.Marshal(wireCfg)
	if err != nil {
		return &Error{Op: "sync", Message: err.Error()}
	}

	handle, release, err := r.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()

	opID := r.nextOpID.Add(1)
	done := make(chan struct{})
	var ctxDone <-chan struct{}
	if ctx != nil {
		ctxDone = ctx.Done()
	}
	go func() {
		select {
		case <-ctxDone:
			r.drv.ReplicaCancel(handle, opID)
		case <-r.closeCh:
			r.drv.ReplicaCancel(handle, opID)
		case <-done:
		}
	}()

	syncErr := r.drv.ReplicaSync(handle, opID, rawCfg, opts.AvoidSnapshots)
	close(done)
	return mapFFIError(ctx, "sync", syncErr)
}
