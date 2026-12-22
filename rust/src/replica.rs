use std::collections::HashMap;
use std::path::PathBuf;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, LazyLock, Mutex, RwLock};
use std::thread::JoinHandle;

use taskchampion::storage::inmemory::InMemoryStorage;
use taskchampion::storage::AccessMode;
use taskchampion::{
    DependencyMap, Operations, Replica, ServerConfig, SqliteStorage, TaskData, Uuid, WorkingSet,
};
use tokio::sync::{mpsc, oneshot};
use tokio_util::sync::CancellationToken;

use crate::abi::{
    clear_out_buffer, ffi_guard, read_slice, read_utf8, write_json_buffer, TcError,
    TC_ACCESS_MODE_READ_ONLY, TC_ACCESS_MODE_READ_WRITE, TC_ERR_INVALID_HANDLE, TC_OK,
};
use crate::deps::DependencyMapDto;
use crate::operations::{operations_from_json, operations_to_dto, parse_uuid};
use crate::sync::ServerConfigDto;
use crate::task::TaskDataDto;
use crate::workingset::WorkingSetDto;

static NEXT_HANDLE: AtomicU64 = AtomicU64::new(1);
static REGISTRY: LazyLock<RwLock<HashMap<u64, Arc<ReplicaHandle>>>> =
    LazyLock::new(|| RwLock::new(HashMap::new()));

struct ReplicaHandle {
    tx: mpsc::UnboundedSender<ReplicaCommand>,
    active_cancels: Arc<Mutex<HashMap<u64, CancellationToken>>>,
    join_handle: Mutex<Option<JoinHandle<()>>>,
}

enum OpenSpec {
    OnDisk {
        dir: PathBuf,
        access_mode: AccessMode,
        create_if_missing: bool,
    },
    InMemory,
}

enum ReplicaBackend {
    Sqlite(Replica<SqliteStorage>),
    InMemory(Replica<InMemoryStorage>),
}

impl ReplicaBackend {
    async fn all_task_data(&mut self) -> Result<HashMap<Uuid, TaskData>, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.all_task_data().await,
            ReplicaBackend::InMemory(r) => r.all_task_data().await,
        }
    }

    async fn all_task_uuids(&mut self) -> Result<Vec<Uuid>, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.all_task_uuids().await,
            ReplicaBackend::InMemory(r) => r.all_task_uuids().await,
        }
    }

    async fn get_task_data(&mut self, uuid: Uuid) -> Result<Option<TaskData>, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.get_task_data(uuid).await,
            ReplicaBackend::InMemory(r) => r.get_task_data(uuid).await,
        }
    }

    async fn get_task_operations(&mut self, uuid: Uuid) -> Result<Operations, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.get_task_operations(uuid).await,
            ReplicaBackend::InMemory(r) => r.get_task_operations(uuid).await,
        }
    }

    async fn working_set(&mut self) -> Result<WorkingSet, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.working_set().await,
            ReplicaBackend::InMemory(r) => r.working_set().await,
        }
    }

    async fn rebuild_working_set(&mut self, renumber: bool) -> Result<(), taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.rebuild_working_set(renumber).await,
            ReplicaBackend::InMemory(r) => r.rebuild_working_set(renumber).await,
        }
    }

    async fn dependency_map(
        &mut self,
        force: bool,
    ) -> Result<Arc<DependencyMap>, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.dependency_map(force).await,
            ReplicaBackend::InMemory(r) => r.dependency_map(force).await,
        }
    }

    async fn commit_operations(&mut self, ops: Operations) -> Result<(), taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.commit_operations(ops).await,
            ReplicaBackend::InMemory(r) => r.commit_operations(ops).await,
        }
    }

    async fn commit_reversed_operations(
        &mut self,
        ops: Operations,
    ) -> Result<bool, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.commit_reversed_operations(ops).await,
            ReplicaBackend::InMemory(r) => r.commit_reversed_operations(ops).await,
        }
    }

    async fn get_undo_operations(&mut self) -> Result<Operations, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.get_undo_operations().await,
            ReplicaBackend::InMemory(r) => r.get_undo_operations().await,
        }
    }

    async fn num_local_operations(&mut self) -> Result<usize, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.num_local_operations().await,
            ReplicaBackend::InMemory(r) => r.num_local_operations().await,
        }
    }

    async fn num_undo_points(&mut self) -> Result<usize, taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.num_undo_points().await,
            ReplicaBackend::InMemory(r) => r.num_undo_points().await,
        }
    }

    async fn expire_tasks(&mut self) -> Result<(), taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.expire_tasks().await,
            ReplicaBackend::InMemory(r) => r.expire_tasks().await,
        }
    }

    async fn sync(
        &mut self,
        server: &mut Box<dyn taskchampion::Server>,
        avoid_snapshots: bool,
    ) -> Result<(), taskchampion::Error> {
        match self {
            ReplicaBackend::Sqlite(r) => r.sync(server, avoid_snapshots).await,
            ReplicaBackend::InMemory(r) => r.sync(server, avoid_snapshots).await,
        }
    }
}

enum ReplicaCommand {
    AllTasks {
        reply: oneshot::Sender<Result<HashMap<String, TaskDataDto>, TcError>>,
    },
    AllTaskUuids {
        reply: oneshot::Sender<Result<Vec<String>, TcError>>,
    },
    GetTaskData {
        uuid: Uuid,
        reply: oneshot::Sender<Result<TaskDataDto, TcError>>,
    },
    GetTaskOperations {
        uuid: Uuid,
        reply: oneshot::Sender<Result<Vec<crate::operations::OperationDto>, TcError>>,
    },
    WorkingSet {
        reply: oneshot::Sender<Result<WorkingSetDto, TcError>>,
    },
    RebuildWorkingSet {
        renumber: bool,
        reply: oneshot::Sender<Result<(), TcError>>,
    },
    DependencyMap {
        force: bool,
        reply: oneshot::Sender<Result<DependencyMapDto, TcError>>,
    },
    CommitOperations {
        ops: Operations,
        reply: oneshot::Sender<Result<(), TcError>>,
    },
    CommitReversedOperations {
        ops: Operations,
        reply: oneshot::Sender<Result<bool, TcError>>,
    },
    GetUndoOperations {
        reply: oneshot::Sender<Result<Vec<crate::operations::OperationDto>, TcError>>,
    },
    NumLocalOperations {
        reply: oneshot::Sender<Result<u64, TcError>>,
    },
    NumUndoPoints {
        reply: oneshot::Sender<Result<u64, TcError>>,
    },
    ExpireTasks {
        reply: oneshot::Sender<Result<(), TcError>>,
    },
    Sync {
        server_config: ServerConfig,
        avoid_snapshots: bool,
        cancel: CancellationToken,
        reply: oneshot::Sender<Result<(), TcError>>,
    },
    Shutdown,
}

fn map_tc_error(err: taskchampion::Error) -> TcError {
    match err {
        taskchampion::Error::Database(msg) => TcError::storage(msg),
        taskchampion::Error::OutOfSync => TcError::sync(err.to_string()),
        taskchampion::Error::Server(msg) => TcError::server(msg),
        taskchampion::Error::ServerUnimplemented => TcError::unsupported(err.to_string()),
        taskchampion::Error::Usage(msg) => TcError::invalid_argument(msg),
        taskchampion::Error::Other(e) => {
            let msg = format!("{e:#}");
            let lower = msg.to_ascii_lowercase();
            if lower.contains("read-only") || lower.contains("sqlite") || lower.contains("storage")
            {
                TcError::storage(msg)
            } else {
                TcError::internal(msg)
            }
        }
        other => TcError::internal(format!("{other:#}")),
    }
}

fn spawn_replica(spec: OpenSpec) -> Result<u64, TcError> {
    let id = NEXT_HANDLE.fetch_add(1, Ordering::Relaxed);
    let (tx, mut rx) = mpsc::unbounded_channel::<ReplicaCommand>();
    let (ready_tx, ready_rx) = std::sync::mpsc::sync_channel::<Result<(), TcError>>(1);
    let active_cancels = Arc::new(Mutex::new(HashMap::new()));

    let thread_name = format!("tc-replica-{id}");
    let join_handle = std::thread::Builder::new()
        .name(thread_name)
        .spawn(move || {
            let rt = match tokio::runtime::Builder::new_current_thread()
                .enable_all()
                .build()
            {
                Ok(rt) => rt,
                Err(e) => {
                    let _ = ready_tx.send(Err(TcError::internal(format!(
                        "failed to build tokio runtime: {e}"
                    ))));
                    return;
                }
            };

            rt.block_on(async move {
                let mut replica = match spec {
                    OpenSpec::OnDisk {
                        dir,
                        access_mode,
                        create_if_missing,
                    } => match SqliteStorage::new(dir, access_mode, create_if_missing).await {
                        Ok(storage) => ReplicaBackend::Sqlite(Replica::new(storage)),
                        Err(e) => {
                            let _ = ready_tx.send(Err(TcError::storage(format!("{e:#}"))));
                            return;
                        }
                    },
                    OpenSpec::InMemory => {
                        ReplicaBackend::InMemory(Replica::new(InMemoryStorage::new()))
                    }
                };

                if ready_tx.send(Ok(())).is_err() {
                    return;
                }

                while let Some(cmd) = rx.recv().await {
                    match cmd {
                        ReplicaCommand::AllTasks { reply } => {
                            let res = replica.all_task_data().await.map_err(map_tc_error).map(
                                |map| {
                                    map.iter()
                                        .map(|(u, data)| {
                                            (u.hyphenated().to_string(), TaskDataDto::from(data))
                                        })
                                        .collect()
                                },
                            );
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::AllTaskUuids { reply } => {
                            let res = replica
                                .all_task_uuids()
                                .await
                                .map_err(map_tc_error)
                                .map(|uuids| {
                                    uuids
                                        .into_iter()
                                        .map(|u| u.hyphenated().to_string())
                                        .collect()
                                });
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::GetTaskData { uuid, reply } => {
                            let res = match replica.get_task_data(uuid).await {
                                Ok(Some(data)) => Ok(TaskDataDto::from(&data)),
                                Ok(None) => {
                                    Err(TcError::not_found(format!("task {uuid} not found")))
                                }
                                Err(e) => Err(map_tc_error(e)),
                            };
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::GetTaskOperations { uuid, reply } => {
                            let res = replica
                                .get_task_operations(uuid)
                                .await
                                .map_err(map_tc_error)
                                .map(|ops| operations_to_dto(&ops));
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::WorkingSet { reply } => {
                            let res = replica
                                .working_set()
                                .await
                                .map_err(map_tc_error)
                                .map(|ws| WorkingSetDto::from(&ws));
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::RebuildWorkingSet { renumber, reply } => {
                            let res = replica
                                .rebuild_working_set(renumber)
                                .await
                                .map_err(map_tc_error);
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::DependencyMap { force, reply } => {
                            let res = async {
                                let uuids = replica.all_task_uuids().await.map_err(map_tc_error)?;
                                let dm =
                                    replica.dependency_map(force).await.map_err(map_tc_error)?;
                                Ok(DependencyMapDto::from_depmap(&dm, &uuids))
                            }
                            .await;
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::CommitOperations { ops, reply } => {
                            let res = replica.commit_operations(ops).await.map_err(map_tc_error);
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::CommitReversedOperations { ops, reply } => {
                            let res = replica
                                .commit_reversed_operations(ops)
                                .await
                                .map_err(map_tc_error);
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::GetUndoOperations { reply } => {
                            let res = replica
                                .get_undo_operations()
                                .await
                                .map_err(map_tc_error)
                                .map(|ops| operations_to_dto(&ops));
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::NumLocalOperations { reply } => {
                            let res = replica
                                .num_local_operations()
                                .await
                                .map_err(map_tc_error)
                                .map(|n| n as u64);
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::NumUndoPoints { reply } => {
                            let res = replica
                                .num_undo_points()
                                .await
                                .map_err(map_tc_error)
                                .map(|n| n as u64);
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::ExpireTasks { reply } => {
                            let res = replica.expire_tasks().await.map_err(map_tc_error);
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::Sync {
                            server_config,
                            avoid_snapshots,
                            cancel,
                            reply,
                        } => {
                            let res = tokio::select! {
                                biased;
                                _ = cancel.cancelled() => Err(TcError::cancelled("sync cancelled")),
                                result = async {
                                    let mut server = server_config.into_server().await.map_err(map_tc_error)?;
                                    replica.sync(&mut server, avoid_snapshots).await.map_err(map_tc_error)
                                } => result,
                            };
                            let _ = reply.send(res);
                        }
                        ReplicaCommand::Shutdown => break,
                    }
                }
            });
        })
        .map_err(|e| TcError::internal(format!("failed to spawn replica worker thread: {e}")))?;

    match ready_rx.recv() {
        Ok(Ok(())) => {
            let handle = Arc::new(ReplicaHandle {
                tx,
                active_cancels,
                join_handle: Mutex::new(Some(join_handle)),
            });
            let mut reg = REGISTRY
                .write()
                .map_err(|_| TcError::internal("handle registry lock poisoned"))?;
            reg.insert(id, handle);
            Ok(id)
        }
        Ok(Err(err)) => {
            let _ = join_handle.join();
            Err(err)
        }
        Err(_) => {
            let _ = join_handle.join();
            Err(TcError::internal("replica worker exited unexpectedly"))
        }
    }
}

fn lookup_handle(handle: u64) -> Result<Arc<ReplicaHandle>, TcError> {
    if handle == 0 {
        return Err(TcError::invalid_handle("invalid replica handle 0"));
    }
    let reg = REGISTRY
        .read()
        .map_err(|_| TcError::internal("handle registry lock poisoned"))?;
    reg.get(&handle).cloned().ok_or_else(|| {
        TcError::invalid_handle(format!("invalid or closed replica handle {handle}"))
    })
}

fn call_replica<T, F>(handle: u64, build_cmd: F) -> Result<T, TcError>
where
    F: FnOnce(oneshot::Sender<Result<T, TcError>>) -> ReplicaCommand,
{
    let entry = lookup_handle(handle)?;
    let (reply_tx, reply_rx) = oneshot::channel();
    entry
        .tx
        .send(build_cmd(reply_tx))
        .map_err(|_| TcError::closed("replica worker has shut down"))?;
    reply_rx
        .blocking_recv()
        .map_err(|_| TcError::closed("replica worker dropped reply channel"))?
}

struct CancelGuard {
    map: Arc<Mutex<HashMap<u64, CancellationToken>>>,
    op_id: u64,
}

impl Drop for CancelGuard {
    fn drop(&mut self) {
        if let Ok(mut guard) = self.map.lock() {
            guard.remove(&self.op_id);
        }
    }
}

fn parse_access_mode(mode: i32) -> Result<AccessMode, TcError> {
    match mode {
        TC_ACCESS_MODE_READ_WRITE => Ok(AccessMode::ReadWrite),
        TC_ACCESS_MODE_READ_ONLY => Ok(AccessMode::ReadOnly),
        other => Err(TcError::invalid_argument(format!(
            "invalid access_mode {other}"
        ))),
    }
}

/// Open an on-disk SQLite-backed Replica on its own worker thread.
///
/// # Safety
/// `dir_ptr` must be readable for `dir_len` bytes when `dir_len > 0`.
/// `out_handle` must be non-null and valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_open_on_disk(
    dir_ptr: *const u8,
    dir_len: usize,
    access_mode: i32,
    create_if_missing: u8,
    out_handle: *mut u64,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    if !out_handle.is_null() {
        *out_handle = 0;
    }
    ffi_guard(err_ptr, err_len, || {
        if out_handle.is_null() {
            return Err(TcError::invalid_argument("out_handle is null"));
        }
        let dir = read_utf8(dir_ptr, dir_len, "dir")?;
        if dir.is_empty() {
            return Err(TcError::invalid_argument("dir must not be empty"));
        }
        let mode = parse_access_mode(access_mode)?;
        let id = spawn_replica(OpenSpec::OnDisk {
            dir: PathBuf::from(dir),
            access_mode: mode,
            create_if_missing: create_if_missing != 0,
        })?;
        *out_handle = id;
        Ok(())
    })
}

/// Open an in-memory Replica on its own worker thread.
///
/// # Safety
/// `out_handle` must be non-null and valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_open_in_memory(
    out_handle: *mut u64,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    if !out_handle.is_null() {
        *out_handle = 0;
    }
    ffi_guard(err_ptr, err_len, || {
        if out_handle.is_null() {
            return Err(TcError::invalid_argument("out_handle is null"));
        }
        let id = spawn_replica(OpenSpec::InMemory)?;
        *out_handle = id;
        Ok(())
    })
}

/// Close a Replica handle, cancel any in-flight syncs, and join its worker thread.
///
/// # Safety
/// `err_ptr` and `err_len` must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_close(
    handle: u64,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    ffi_guard(err_ptr, err_len, || {
        if handle == 0 {
            return Err(TcError::invalid_handle("invalid replica handle 0"));
        }
        let entry = {
            let mut reg = REGISTRY
                .write()
                .map_err(|_| TcError::internal("handle registry lock poisoned"))?;
            reg.remove(&handle)
        }
        .ok_or_else(|| {
            TcError::invalid_handle(format!("invalid or closed replica handle {handle}"))
        })?;

        if let Ok(mut cancels) = entry.active_cancels.lock() {
            for (_, token) in cancels.drain() {
                token.cancel();
            }
        }
        let _ = entry.tx.send(ReplicaCommand::Shutdown);
        if let Ok(mut jh) = entry.join_handle.lock() {
            if let Some(thread) = jh.take() {
                let _ = thread.join();
            }
        }
        Ok(())
    })
}

/// Signal cancellation for an in-flight operation (such as `tc_replica_sync`).
///
/// Returns `TC_OK` if the handle exists (even if the operation already finished),
/// or `TC_ERR_INVALID_HANDLE` if the handle is invalid or closed.
#[no_mangle]
pub extern "C" fn tc_replica_cancel(handle: u64, op_id: u64) -> i32 {
    match std::panic::catch_unwind(|| {
        let entry = match lookup_handle(handle) {
            Ok(e) => e,
            Err(_) => return TC_ERR_INVALID_HANDLE,
        };
        if let Ok(cancels) = entry.active_cancels.lock() {
            if let Some(token) = cancels.get(&op_id) {
                token.cancel();
            }
        }
        TC_OK
    }) {
        Ok(code) => code,
        Err(_) => crate::abi::TC_ERR_PANIC,
    }
}

/// Fetch all tasks as a JSON map of UUID string -> TaskData JSON object.
///
/// # Safety
/// `out_ptr` and `out_len` must be valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_all_tasks(
    handle: u64,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    clear_out_buffer(out_ptr, out_len);
    ffi_guard(err_ptr, err_len, || {
        let tasks = call_replica(handle, |reply| ReplicaCommand::AllTasks { reply })?;
        write_json_buffer(&tasks, out_ptr, out_len)
    })
}

/// Fetch all task UUIDs as a JSON array of canonical UUID strings.
///
/// # Safety
/// `out_ptr` and `out_len` must be valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_all_task_uuids(
    handle: u64,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    clear_out_buffer(out_ptr, out_len);
    ffi_guard(err_ptr, err_len, || {
        let uuids = call_replica(handle, |reply| ReplicaCommand::AllTaskUuids { reply })?;
        write_json_buffer(&uuids, out_ptr, out_len)
    })
}

/// Fetch a single task's raw TaskData JSON object, returning `TC_ERR_NOT_FOUND`
/// if no task with the given UUID exists.
///
/// # Safety
/// `uuid_ptr` must be readable for `uuid_len` bytes when `uuid_len > 0`.
/// `out_ptr` and `out_len` must be valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_get_task_data(
    handle: u64,
    uuid_ptr: *const u8,
    uuid_len: usize,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    clear_out_buffer(out_ptr, out_len);
    ffi_guard(err_ptr, err_len, || {
        let uuid_str = read_utf8(uuid_ptr, uuid_len, "uuid")?;
        let uuid = parse_uuid(uuid_str)?;
        let data = call_replica(handle, |reply| ReplicaCommand::GetTaskData { uuid, reply })?;
        write_json_buffer(&data, out_ptr, out_len)
    })
}

/// Fetch all operations for a given task UUID as a JSON array.
///
/// # Safety
/// `uuid_ptr` must be readable for `uuid_len` bytes when `uuid_len > 0`.
/// `out_ptr` and `out_len` must be valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_get_task_operations(
    handle: u64,
    uuid_ptr: *const u8,
    uuid_len: usize,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    clear_out_buffer(out_ptr, out_len);
    ffi_guard(err_ptr, err_len, || {
        let uuid_str = read_utf8(uuid_ptr, uuid_len, "uuid")?;
        let uuid = parse_uuid(uuid_str)?;
        let ops = call_replica(handle, |reply| ReplicaCommand::GetTaskOperations {
            uuid,
            reply,
        })?;
        write_json_buffer(&ops, out_ptr, out_len)
    })
}

/// Fetch the current working set snapshot as JSON.
///
/// # Safety
/// `out_ptr` and `out_len` must be valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_working_set(
    handle: u64,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    clear_out_buffer(out_ptr, out_len);
    ffi_guard(err_ptr, err_len, || {
        let ws = call_replica(handle, |reply| ReplicaCommand::WorkingSet { reply })?;
        write_json_buffer(&ws, out_ptr, out_len)
    })
}

/// Rebuild the replica's working set, optionally renumbering existing tasks.
///
/// # Safety
/// `err_ptr` and `err_len` must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_rebuild_working_set(
    handle: u64,
    renumber: u8,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    ffi_guard(err_ptr, err_len, || {
        call_replica(handle, |reply| ReplicaCommand::RebuildWorkingSet {
            renumber: renumber != 0,
            reply,
        })
    })
}

/// Fetch the replica's dependency map snapshot as JSON.
///
/// # Safety
/// `out_ptr` and `out_len` must be valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_dependency_map(
    handle: u64,
    force: u8,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    clear_out_buffer(out_ptr, out_len);
    ffi_guard(err_ptr, err_len, || {
        let dm = call_replica(handle, |reply| ReplicaCommand::DependencyMap {
            force: force != 0,
            reply,
        })?;
        write_json_buffer(&dm, out_ptr, out_len)
    })
}

/// Commit a JSON array of operations to the replica.
///
/// # Safety
/// `ops_ptr` must be readable for `ops_len` bytes when `ops_len > 0`.
/// `err_ptr` and `err_len` must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_commit_operations(
    handle: u64,
    ops_ptr: *const u8,
    ops_len: usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    ffi_guard(err_ptr, err_len, || {
        let raw = read_slice(ops_ptr, ops_len)?;
        let ops = operations_from_json(raw)?;
        call_replica(handle, |reply| ReplicaCommand::CommitOperations {
            ops,
            reply,
        })
    })
}

/// Commit reversed operations (undo) to the replica.
///
/// # Safety
/// `ops_ptr` must be readable for `ops_len` bytes when `ops_len > 0`.
/// `out_committed` must be non-null and valid for writes. `err_ptr` and
/// `err_len` must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_commit_reversed_operations(
    handle: u64,
    ops_ptr: *const u8,
    ops_len: usize,
    out_committed: *mut u8,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    if !out_committed.is_null() {
        *out_committed = 0;
    }
    ffi_guard(err_ptr, err_len, || {
        if out_committed.is_null() {
            return Err(TcError::invalid_argument("out_committed is null"));
        }
        let raw = read_slice(ops_ptr, ops_len)?;
        let ops = operations_from_json(raw)?;
        let committed = call_replica(handle, |reply| ReplicaCommand::CommitReversedOperations {
            ops,
            reply,
        })?;
        *out_committed = u8::from(committed);
        Ok(())
    })
}

/// Fetch undo operations back to the last undo point as a JSON array.
///
/// # Safety
/// `out_ptr` and `out_len` must be valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_get_undo_operations(
    handle: u64,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    clear_out_buffer(out_ptr, out_len);
    ffi_guard(err_ptr, err_len, || {
        let ops = call_replica(handle, |reply| ReplicaCommand::GetUndoOperations { reply })?;
        write_json_buffer(&ops, out_ptr, out_len)
    })
}

/// Query the number of local (unsynced) operations in the replica.
///
/// # Safety
/// `out_count` must be non-null and valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_num_local_operations(
    handle: u64,
    out_count: *mut u64,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    if !out_count.is_null() {
        *out_count = 0;
    }
    ffi_guard(err_ptr, err_len, || {
        if out_count.is_null() {
            return Err(TcError::invalid_argument("out_count is null"));
        }
        let count = call_replica(handle, |reply| ReplicaCommand::NumLocalOperations { reply })?;
        *out_count = count;
        Ok(())
    })
}

/// Query the number of undo points available in the replica.
///
/// # Safety
/// `out_count` must be non-null and valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_num_undo_points(
    handle: u64,
    out_count: *mut u64,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    if !out_count.is_null() {
        *out_count = 0;
    }
    ffi_guard(err_ptr, err_len, || {
        if out_count.is_null() {
            return Err(TcError::invalid_argument("out_count is null"));
        }
        let count = call_replica(handle, |reply| ReplicaCommand::NumUndoPoints { reply })?;
        *out_count = count;
        Ok(())
    })
}

/// Expire old completed/deleted tasks in the replica.
///
/// # Safety
/// `err_ptr` and `err_len` must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_expire_tasks(
    handle: u64,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    ffi_guard(err_ptr, err_len, || {
        call_replica(handle, |reply| ReplicaCommand::ExpireTasks { reply })
    })
}

/// Synchronize the replica with the configured server. Cancellable via
/// [`tc_replica_cancel`] using the same `handle` and `op_id`.
///
/// # Safety
/// `server_cfg_ptr` must be readable for `server_cfg_len` bytes when
/// `server_cfg_len > 0`. `err_ptr` and `err_len` must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_replica_sync(
    handle: u64,
    op_id: u64,
    server_cfg_ptr: *const u8,
    server_cfg_len: usize,
    avoid_snapshots: u8,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    ffi_guard(err_ptr, err_len, || {
        let raw = read_slice(server_cfg_ptr, server_cfg_len)?;
        let cfg_dto: ServerConfigDto = serde_json::from_slice(raw)?;
        let server_config = cfg_dto.into_server_config()?;

        let entry = lookup_handle(handle)?;
        let cancel = CancellationToken::new();
        {
            let mut cancels = entry
                .active_cancels
                .lock()
                .map_err(|_| TcError::internal("cancel map lock poisoned"))?;
            cancels.insert(op_id, cancel.clone());
        }
        let _guard = CancelGuard {
            map: Arc::clone(&entry.active_cancels),
            op_id,
        };

        let (reply_tx, reply_rx) = oneshot::channel();
        entry
            .tx
            .send(ReplicaCommand::Sync {
                server_config,
                avoid_snapshots: avoid_snapshots != 0,
                cancel,
                reply: reply_tx,
            })
            .map_err(|_| TcError::closed("replica worker has shut down"))?;
        reply_rx
            .blocking_recv()
            .map_err(|_| TcError::closed("replica worker dropped reply channel"))?
    })
}
