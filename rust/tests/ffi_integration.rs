use std::collections::HashMap;
use std::ptr;
use std::sync::Arc;
use std::thread;

use serde_json::{json, Value};
use taskchampion::storage::inmemory::InMemoryStorage;
use taskchampion::{utc_timestamp, Annotation, Operations, Replica, Status, Tag, Uuid};
use taskchampion_ffi::abi::{
    ffi_guard, tc_abi_version, tc_buffer_free, TC_ABI_VERSION, TC_ACCESS_MODE_READ_ONLY,
    TC_ACCESS_MODE_READ_WRITE, TC_ERR_INVALID_ARGUMENT, TC_ERR_INVALID_HANDLE, TC_ERR_NOT_FOUND,
    TC_ERR_PANIC, TC_ERR_UNSUPPORTED, TC_OK,
};
use taskchampion_ffi::replica::*;
use taskchampion_ffi::version::tc_version_info;

unsafe fn take_buf(ptr: *mut u8, len: usize) -> Vec<u8> {
    if ptr.is_null() {
        return Vec::new();
    }
    let slice = std::slice::from_raw_parts(ptr, len);
    let out = slice.to_vec();
    tc_buffer_free(ptr, len);
    out
}

unsafe fn take_str(ptr: *mut u8, len: usize) -> String {
    String::from_utf8(take_buf(ptr, len)).expect("valid utf-8 buffer")
}

fn open_mem() -> u64 {
    let mut handle = 0u64;
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe { tc_replica_open_in_memory(&mut handle, &mut err_ptr, &mut err_len) };
    assert_eq!(rc, TC_OK, "open_in_memory err: {}", unsafe {
        take_str(err_ptr, err_len)
    });
    assert_ne!(handle, 0);
    handle
}

fn close_handle(handle: u64) -> (i32, String) {
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe { tc_replica_close(handle, &mut err_ptr, &mut err_len) };
    (rc, unsafe { take_str(err_ptr, err_len) })
}

fn commit_json(handle: u64, ops: &Value) {
    let raw = serde_json::to_vec(ops).unwrap();
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe {
        tc_replica_commit_operations(handle, raw.as_ptr(), raw.len(), &mut err_ptr, &mut err_len)
    };
    assert_eq!(rc, TC_OK, "commit err: {}", unsafe {
        take_str(err_ptr, err_len)
    });
}

#[test]
fn test_abi_and_version_info() {
    assert_eq!(tc_abi_version(), TC_ABI_VERSION);

    let mut out_ptr = ptr::null_mut();
    let mut out_len = 0usize;
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe { tc_version_info(&mut out_ptr, &mut out_len, &mut err_ptr, &mut err_len) };
    assert_eq!(rc, TC_OK);
    assert!(err_ptr.is_null());

    let raw = unsafe { take_str(out_ptr, out_len) };
    let v: Value = serde_json::from_str(&raw).unwrap();
    assert_eq!(v["abi_version"], json!(TC_ABI_VERSION));
    assert_eq!(v["ffi_version"], json!(env!("CARGO_PKG_VERSION")));
    let tc_ver = v["taskchampion_version"].as_str().unwrap();
    assert!(
        tc_ver.starts_with("3."),
        "expected taskchampion 3.x version, got {tc_ver}"
    );
    let features = v["features"].as_array().unwrap();
    assert!(features.iter().any(|f| f == "bundled"));
    assert!(features.iter().any(|f| f == "server-local"));
    assert!(features.iter().any(|f| f == "server-sync"));

    // Null buffer free is a safe no-op.
    unsafe { tc_buffer_free(ptr::null_mut(), 0) };
}

#[test]
fn test_panic_capture() {
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe {
        ffi_guard(&mut err_ptr, &mut err_len, || -> Result<(), _> {
            panic!("boom from test");
        })
    };
    assert_eq!(rc, TC_ERR_PANIC);
    let msg = unsafe { take_str(err_ptr, err_len) };
    assert!(
        msg.contains("boom from test"),
        "unexpected panic msg: {msg}"
    );
}

#[test]
fn test_invalid_handle_and_double_close() {
    let mut out_ptr = ptr::null_mut();
    let mut out_len = 0usize;
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;

    let rc =
        unsafe { tc_replica_all_tasks(0, &mut out_ptr, &mut out_len, &mut err_ptr, &mut err_len) };
    assert_eq!(rc, TC_ERR_INVALID_HANDLE);
    assert!(out_ptr.is_null());
    let _ = unsafe { take_str(err_ptr, err_len) };

    assert_eq!(tc_replica_cancel(999_999, 1), TC_ERR_INVALID_HANDLE);

    let handle = open_mem();
    assert_eq!(close_handle(handle).0, TC_OK);
    assert_eq!(close_handle(handle).0, TC_ERR_INVALID_HANDLE);
}

#[test]
fn test_on_disk_lifecycle_and_crud() {
    let dir = tempfile::tempdir().unwrap();
    let dir_str = dir.path().to_str().unwrap();

    // Missing db with create_if_missing=0 should fail.
    let mut handle = 0u64;
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe {
        tc_replica_open_on_disk(
            dir_str.as_ptr(),
            dir_str.len(),
            TC_ACCESS_MODE_READ_WRITE,
            0,
            &mut handle,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_ne!(rc, TC_OK);
    let _ = unsafe { take_str(err_ptr, err_len) };

    // Invalid access mode.
    let rc = unsafe {
        tc_replica_open_on_disk(
            dir_str.as_ptr(),
            dir_str.len(),
            99,
            1,
            &mut handle,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_ERR_INVALID_ARGUMENT);
    let _ = unsafe { take_str(err_ptr, err_len) };

    // Open and create.
    let rc = unsafe {
        tc_replica_open_on_disk(
            dir_str.as_ptr(),
            dir_str.len(),
            TC_ACCESS_MODE_READ_WRITE,
            1,
            &mut handle,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK, "err: {}", unsafe { take_str(err_ptr, err_len) });

    let u1 = Uuid::new_v4().hyphenated().to_string();
    let u2 = Uuid::new_v4().hyphenated().to_string();
    let now = 1_700_000_000i64;
    let ops = json!([
        {"type": "undo_point"},
        {"type": "create", "uuid": u1},
        {"type": "update", "uuid": u1, "property": "status", "old_value": null, "value": "pending", "timestamp": now},
        {"type": "update", "uuid": u1, "property": "description", "old_value": null, "value": "Buy milk", "timestamp": now},
        {"type": "update", "uuid": u1, "property": "entry", "old_value": null, "value": now.to_string(), "timestamp": now},
        {"type": "undo_point"},
        {"type": "create", "uuid": u2},
        {"type": "update", "uuid": u2, "property": "status", "old_value": null, "value": "pending", "timestamp": now},
        {"type": "update", "uuid": u2, "property": "description", "old_value": null, "value": "Make coffee", "timestamp": now},
        {"type": "update", "uuid": u2, "property": format!("dep_{u1}"), "old_value": null, "value": "", "timestamp": now}
    ]);
    commit_json(handle, &ops);

    // Get missing task returns TC_ERR_NOT_FOUND.
    let missing = Uuid::new_v4().hyphenated().to_string();
    let mut out_ptr = ptr::null_mut();
    let mut out_len = 0usize;
    let rc = unsafe {
        tc_replica_get_task_data(
            handle,
            missing.as_ptr(),
            missing.len(),
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_ERR_NOT_FOUND);
    let _ = unsafe { take_str(err_ptr, err_len) };

    // Get existing task data.
    let rc = unsafe {
        tc_replica_get_task_data(
            handle,
            u1.as_ptr(),
            u1.len(),
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let td: Value = serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    assert_eq!(td["uuid"], json!(u1));
    assert_eq!(td["properties"]["description"], json!("Buy milk"));

    // All task UUIDs.
    let rc = unsafe {
        tc_replica_all_task_uuids(
            handle,
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let uuids: Vec<String> = serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    assert_eq!(uuids.len(), 2);

    // Working set rebuild + fetch.
    let rc = unsafe { tc_replica_rebuild_working_set(handle, 1, &mut err_ptr, &mut err_len) };
    assert_eq!(rc, TC_OK);
    let rc = unsafe {
        tc_replica_working_set(
            handle,
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let ws: Value = serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    assert_eq!(ws["items"].as_object().unwrap().len(), 2);

    // Dependency map.
    let rc = unsafe {
        tc_replica_dependency_map(
            handle,
            1,
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let dm: Value = serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    assert_eq!(dm["dependencies"][&u2], json!([u1]));
    assert_eq!(dm["dependents"][&u1], json!([u2]));

    // Local operations & undo points.
    let mut count = 0u64;
    assert_eq!(
        unsafe { tc_replica_num_local_operations(handle, &mut count, &mut err_ptr, &mut err_len) },
        TC_OK
    );
    assert!(count >= 8);
    assert_eq!(
        unsafe { tc_replica_num_undo_points(handle, &mut count, &mut err_ptr, &mut err_len) },
        TC_OK
    );
    assert_eq!(count, 2);

    // Get undo operations & commit reversed operations.
    let rc = unsafe {
        tc_replica_get_undo_operations(
            handle,
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let undo_raw = unsafe { take_buf(out_ptr, out_len) };
    let mut committed = 0u8;
    let rc = unsafe {
        tc_replica_commit_reversed_operations(
            handle,
            undo_raw.as_ptr(),
            undo_raw.len(),
            &mut committed,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    assert_eq!(committed, 1);

    // Task operations & expire tasks.
    let rc = unsafe {
        tc_replica_get_task_operations(
            handle,
            u1.as_ptr(),
            u1.len(),
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let ops_u1: Vec<Value> = serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    assert!(!ops_u1.is_empty());

    let rc = unsafe { tc_replica_expire_tasks(handle, &mut err_ptr, &mut err_len) };
    assert_eq!(rc, TC_OK);

    assert_eq!(close_handle(handle).0, TC_OK);

    // Reopen read-only and verify u1 persisted while u2 was undone.
    let rc = unsafe {
        tc_replica_open_on_disk(
            dir_str.as_ptr(),
            dir_str.len(),
            TC_ACCESS_MODE_READ_ONLY,
            0,
            &mut handle,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let rc = unsafe {
        tc_replica_all_tasks(
            handle,
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let all: HashMap<String, Value> =
        serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    assert!(all.contains_key(&u1));
    assert!(!all.contains_key(&u2));
    assert_eq!(close_handle(handle).0, TC_OK);
}

#[test]
fn test_multithreaded_serialization() {
    let handle = Arc::new(open_mem());
    let mut threads = Vec::new();
    for t in 0..16 {
        let h = *handle;
        threads.push(thread::spawn(move || {
            for i in 0..5 {
                let uuid = Uuid::new_v4().hyphenated().to_string();
                let ops = json!([
                    {"type": "create", "uuid": uuid},
                    {"type": "update", "uuid": uuid, "property": "status", "old_value": null, "value": "pending", "timestamp": 1_700_000_000i64},
                    {"type": "update", "uuid": uuid, "property": "description", "old_value": null, "value": format!("t{t}-i{i}"), "timestamp": 1_700_000_000i64},
                    {"type": "undo_point"}
                ]);
                commit_json(h, &ops);
                let mut out_ptr = ptr::null_mut();
                let mut out_len = 0usize;
                let mut err_ptr = ptr::null_mut();
                let mut err_len = 0usize;
                let rc = unsafe {
                    tc_replica_all_task_uuids(h, &mut out_ptr, &mut out_len, &mut err_ptr, &mut err_len)
                };
                assert_eq!(rc, TC_OK);
                let _ = unsafe { take_buf(out_ptr, out_len) };
            }
        }));
    }
    for th in threads {
        th.join().unwrap();
    }

    let mut out_ptr = ptr::null_mut();
    let mut out_len = 0usize;
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe {
        tc_replica_all_task_uuids(
            *handle,
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let uuids: Vec<String> = serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    assert_eq!(uuids.len(), 80);
    assert_eq!(close_handle(*handle).0, TC_OK);
}

#[test]
fn test_sync_local_and_unsupported_backend() {
    let server_dir = tempfile::tempdir().unwrap();
    let h1 = open_mem();
    let h2 = open_mem();

    let u = Uuid::new_v4().hyphenated().to_string();
    let ops = json!([
        {"type": "create", "uuid": u},
        {"type": "update", "uuid": u, "property": "status", "old_value": null, "value": "pending", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": u, "property": "description", "old_value": null, "value": "Synced task", "timestamp": 1_700_000_000i64},
        {"type": "undo_point"}
    ]);
    commit_json(h1, &ops);

    let cfg = serde_json::to_vec(&json!({
        "type": "local",
        "server_dir": server_dir.path().to_str().unwrap(),
    }))
    .unwrap();

    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe {
        tc_replica_sync(
            h1,
            1,
            cfg.as_ptr(),
            cfg.len(),
            0,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK, "sync h1 err: {}", unsafe {
        take_str(err_ptr, err_len)
    });

    let rc = unsafe {
        tc_replica_sync(
            h2,
            2,
            cfg.as_ptr(),
            cfg.len(),
            0,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK, "sync h2 err: {}", unsafe {
        take_str(err_ptr, err_len)
    });

    let mut out_ptr = ptr::null_mut();
    let mut out_len = 0usize;
    let rc = unsafe {
        tc_replica_get_task_data(
            h2,
            u.as_ptr(),
            u.len(),
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let td: Value = serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    assert_eq!(td["properties"]["description"], json!("Synced task"));

    // AWS backend should return TC_ERR_UNSUPPORTED in default build.
    if !cfg!(feature = "server-aws") {
        let aws_cfg = serde_json::to_vec(&json!({
            "type": "aws",
            "region": "us-east-1",
            "bucket": "test-bucket",
        }))
        .unwrap();
        let rc = unsafe {
            tc_replica_sync(
                h1,
                3,
                aws_cfg.as_ptr(),
                aws_cfg.len(),
                0,
                &mut err_ptr,
                &mut err_len,
            )
        };
        assert_eq!(rc, TC_ERR_UNSUPPORTED);
        let _ = unsafe { take_str(err_ptr, err_len) };
    }

    assert_eq!(close_handle(h1).0, TC_OK);
    assert_eq!(close_handle(h2).0, TC_OK);
}

#[test]
fn test_differential_task_properties() {
    let rt = tokio::runtime::Builder::new_current_thread()
        .enable_all()
        .build()
        .unwrap();

    let dep_uuid = Uuid::parse_str("11111111-1111-4111-8111-111111111111").unwrap();
    let task_uuid = Uuid::parse_str("22222222-2222-4222-8222-222222222222").unwrap();
    let ts = utc_timestamp(1_700_000_000);
    let tag: Tag = "work".try_into().unwrap();

    // Generate reference property map using upstream taskchampion::Task.
    let expected_props: HashMap<String, String> = rt.block_on(async {
        let mut replica = Replica::new(InMemoryStorage::new());
        let mut ops = Operations::new();
        let mut task = replica.create_task(task_uuid, &mut ops).await.unwrap();
        task.set_status(Status::Pending, &mut ops).unwrap();
        task.set_description("Ship FFI".into(), &mut ops).unwrap();
        task.set_entry(Some(ts), &mut ops).unwrap();
        task.set_due(Some(ts), &mut ops).unwrap();
        task.set_wait(Some(ts), &mut ops).unwrap();
        task.set_priority("H".into(), &mut ops).unwrap();
        task.add_tag(&tag, &mut ops).unwrap();
        task.add_annotation(
            Annotation {
                entry: ts,
                description: "Initial note".into(),
            },
            &mut ops,
        )
        .unwrap();
        task.add_dependency(dep_uuid, &mut ops).unwrap();
        task.set_user_defined_attribute("custom.key", "val", &mut ops)
            .unwrap();
        replica.commit_operations(ops).await.unwrap();
        let td = replica.get_task_data(task_uuid).await.unwrap().unwrap();
        td.iter()
            .filter(|(k, _)| k.as_str() != "modified")
            .map(|(k, v)| (k.clone(), v.clone()))
            .collect()
    });

    // Apply matching property map via the C-ABI and assert exact equality.
    let handle = open_mem();
    let ops = json!([
        {"type": "create", "uuid": task_uuid.hyphenated().to_string()},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "status", "old_value": null, "value": "pending", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "description", "old_value": null, "value": "Ship FFI", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "entry", "old_value": null, "value": "1700000000", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "due", "old_value": null, "value": "1700000000", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "wait", "old_value": null, "value": "1700000000", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "priority", "old_value": null, "value": "H", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "tag_work", "old_value": null, "value": "", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "annotation_1700000000", "old_value": null, "value": "Initial note", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": format!("dep_{dep_uuid}"), "old_value": null, "value": "", "timestamp": 1_700_000_000i64},
        {"type": "update", "uuid": task_uuid.hyphenated().to_string(), "property": "custom.key", "old_value": null, "value": "val", "timestamp": 1_700_000_000i64}
    ]);
    commit_json(handle, &ops);

    let u_str = task_uuid.hyphenated().to_string();
    let mut out_ptr = ptr::null_mut();
    let mut out_len = 0usize;
    let mut err_ptr = ptr::null_mut();
    let mut err_len = 0usize;
    let rc = unsafe {
        tc_replica_get_task_data(
            handle,
            u_str.as_ptr(),
            u_str.len(),
            &mut out_ptr,
            &mut out_len,
            &mut err_ptr,
            &mut err_len,
        )
    };
    assert_eq!(rc, TC_OK);
    let actual: Value = serde_json::from_str(&unsafe { take_str(out_ptr, out_len) }).unwrap();
    let actual_props: HashMap<String, String> =
        serde_json::from_value(actual["properties"].clone()).unwrap();
    assert_eq!(actual_props, expected_props);
    assert_eq!(close_handle(handle).0, TC_OK);
}
