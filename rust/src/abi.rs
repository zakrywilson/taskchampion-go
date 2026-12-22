use std::panic::{catch_unwind, AssertUnwindSafe};
use std::ptr;

/// Current C-ABI version. Incremented on any breaking change to exported
/// symbols, status codes, or wire payload schemas.
pub const TC_ABI_VERSION: u32 = 1;

// Status codes returned by extern "C" entrypoints.
pub const TC_OK: i32 = 0;
pub const TC_ERR_INVALID_ARGUMENT: i32 = 1;
pub const TC_ERR_INVALID_HANDLE: i32 = 2;
pub const TC_ERR_CLOSED: i32 = 3;
pub const TC_ERR_NOT_FOUND: i32 = 4;
pub const TC_ERR_STORAGE: i32 = 5;
pub const TC_ERR_SYNC: i32 = 6;
pub const TC_ERR_SERVER: i32 = 7;
pub const TC_ERR_UNSUPPORTED: i32 = 8;
pub const TC_ERR_CANCELLED: i32 = 9;
pub const TC_ERR_SERIALIZATION: i32 = 10;
pub const TC_ERR_INTERNAL: i32 = 11;
pub const TC_ERR_PANIC: i32 = 12;

// Access modes for opening on-disk SQLite replicas.
pub const TC_ACCESS_MODE_READ_WRITE: i32 = 0;
pub const TC_ACCESS_MODE_READ_ONLY: i32 = 1;

#[derive(Debug, Clone)]
pub struct TcError {
    pub code: i32,
    pub message: String,
}

impl TcError {
    pub fn new(code: i32, message: impl Into<String>) -> Self {
        Self {
            code,
            message: message.into(),
        }
    }

    pub fn invalid_argument(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_INVALID_ARGUMENT, msg)
    }

    pub fn invalid_handle(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_INVALID_HANDLE, msg)
    }

    pub fn closed(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_CLOSED, msg)
    }

    pub fn not_found(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_NOT_FOUND, msg)
    }

    pub fn storage(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_STORAGE, msg)
    }

    pub fn sync(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_SYNC, msg)
    }

    pub fn server(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_SERVER, msg)
    }

    pub fn unsupported(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_UNSUPPORTED, msg)
    }

    pub fn cancelled(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_CANCELLED, msg)
    }

    pub fn serialization(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_SERIALIZATION, msg)
    }

    pub fn internal(msg: impl Into<String>) -> Self {
        Self::new(TC_ERR_INTERNAL, msg)
    }
}

impl From<serde_json::Error> for TcError {
    fn from(err: serde_json::Error) -> Self {
        Self::serialization(err.to_string())
    }
}

impl std::fmt::Display for TcError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.write_str(&self.message)
    }
}

impl std::error::Error for TcError {}

/// Safely clear an output buffer pointer/length pair if non-null.
///
/// # Safety
/// If `out_ptr` is non-null it must be valid for writes. If `out_len` is
/// non-null it must be valid for writes.
pub unsafe fn clear_out_buffer(out_ptr: *mut *mut u8, out_len: *mut usize) {
    if !out_ptr.is_null() {
        *out_ptr = ptr::null_mut();
    }
    if !out_len.is_null() {
        *out_len = 0;
    }
}

/// Write a Rust-owned byte vector into caller-provided output pointers.
///
/// If `data` is empty, writes `(NULL, 0)`. Otherwise allocates a `Box<[u8]>`
/// that the caller must free with [`tc_buffer_free`].
///
/// # Safety
/// `out_ptr` and `out_len` must be non-null and valid for writes.
pub unsafe fn write_out_buffer(
    data: Vec<u8>,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
) -> Result<(), TcError> {
    if out_ptr.is_null() || out_len.is_null() {
        return Err(TcError::invalid_argument(
            "output buffer pointer or length is null",
        ));
    }
    if data.is_empty() {
        *out_ptr = ptr::null_mut();
        *out_len = 0;
        return Ok(());
    }
    let len = data.len();
    let boxed: Box<[u8]> = data.into_boxed_slice();
    let raw = Box::into_raw(boxed) as *mut u8;
    *out_ptr = raw;
    *out_len = len;
    Ok(())
}

/// Write a UTF-8 error message into optional caller-provided error out-params.
///
/// # Safety
/// If non-null, `err_ptr` and `err_len` must be valid for writes.
pub unsafe fn write_err_buffer(err_ptr: *mut *mut u8, err_len: *mut usize, message: &str) {
    if err_ptr.is_null() || err_len.is_null() {
        return;
    }
    let bytes = message.as_bytes();
    if bytes.is_empty() {
        *err_ptr = ptr::null_mut();
        *err_len = 0;
        return;
    }
    let boxed: Box<[u8]> = bytes.to_vec().into_boxed_slice();
    let len = boxed.len();
    let raw = Box::into_raw(boxed) as *mut u8;
    *err_ptr = raw;
    *err_len = len;
}

/// Read an input byte slice without dereferencing `ptr` when `len == 0`.
///
/// # Safety
/// When `len > 0`, `ptr` must be non-null and point to at least `len` readable
/// bytes valid for the lifetime `'a`.
pub unsafe fn read_slice<'a>(ptr: *const u8, len: usize) -> Result<&'a [u8], TcError> {
    if len == 0 {
        return Ok(&[]);
    }
    if ptr.is_null() {
        return Err(TcError::invalid_argument(
            "null pointer with non-zero length",
        ));
    }
    Ok(std::slice::from_raw_parts(ptr, len))
}

/// Read a UTF-8 input string slice from a pointer and byte length.
///
/// # Safety
/// Same safety preconditions as [`read_slice`].
pub unsafe fn read_utf8<'a>(ptr: *const u8, len: usize, field: &str) -> Result<&'a str, TcError> {
    let bytes = read_slice(ptr, len)?;
    std::str::from_utf8(bytes)
        .map_err(|e| TcError::invalid_argument(format!("{field} is not valid UTF-8: {e}")))
}

/// Serialize `value` as JSON and write it into the caller's output buffer.
///
/// # Safety
/// `out_ptr` and `out_len` must be non-null and valid for writes.
pub unsafe fn write_json_buffer<T: serde::Serialize>(
    value: &T,
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
) -> Result<(), TcError> {
    if out_ptr.is_null() || out_len.is_null() {
        return Err(TcError::invalid_argument(
            "output buffer pointer or length is null",
        ));
    }
    let json = serde_json::to_vec(value)?;
    write_out_buffer(json, out_ptr, out_len)
}

fn panic_payload_message(payload: Box<dyn std::any::Any + Send>) -> String {
    if let Some(s) = payload.downcast_ref::<&str>() {
        (*s).to_string()
    } else if let Some(s) = payload.downcast_ref::<String>() {
        s.clone()
    } else {
        "unknown Rust panic".to_string()
    }
}

/// Wrap an FFI entrypoint with panic catching and consistent error out-param
/// initialization.
///
/// # Safety
/// `err_ptr` and `err_len` must either be null or valid for writes.
pub unsafe fn ffi_guard<F>(err_ptr: *mut *mut u8, err_len: *mut usize, f: F) -> i32
where
    F: FnOnce() -> Result<(), TcError>,
{
    clear_out_buffer(err_ptr, err_len);
    match catch_unwind(AssertUnwindSafe(f)) {
        Ok(Ok(())) => TC_OK,
        Ok(Err(err)) => {
            write_err_buffer(err_ptr, err_len, &err.message);
            err.code
        }
        Err(payload) => {
            let msg = format!(
                "panic across FFI boundary: {}",
                panic_payload_message(payload)
            );
            write_err_buffer(err_ptr, err_len, &msg);
            TC_ERR_PANIC
        }
    }
}

/// Free a byte buffer previously allocated by this library.
///
/// Passing `NULL` is a safe no-op.
///
/// # Safety
/// `ptr` and `len` must match a buffer returned by this library and must only
/// be freed once.
#[no_mangle]
pub unsafe extern "C" fn tc_buffer_free(ptr: *mut u8, len: usize) {
    if ptr.is_null() {
        return;
    }
    let _ = catch_unwind(AssertUnwindSafe(|| {
        let slice = std::slice::from_raw_parts_mut(ptr, len);
        let _ = Box::from_raw(slice as *mut [u8]);
    }));
}

/// Return the C-ABI version implemented by this library.
#[no_mangle]
pub extern "C" fn tc_abi_version() -> u32 {
    TC_ABI_VERSION
}
