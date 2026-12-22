use serde::Serialize;

use crate::abi::{clear_out_buffer, ffi_guard, write_json_buffer, TC_ABI_VERSION};

#[derive(Debug, Serialize)]
pub struct VersionInfoDto {
    pub abi_version: u32,
    pub ffi_version: &'static str,
    pub taskchampion_version: &'static str,
    pub features: Vec<&'static str>,
}

pub fn version_info() -> VersionInfoDto {
    let mut features = Vec::new();
    if cfg!(feature = "bundled") {
        features.push("bundled");
    }
    if cfg!(feature = "server-local") {
        features.push("server-local");
    }
    if cfg!(feature = "server-sync") {
        features.push("server-sync");
    }
    if cfg!(feature = "server-aws") {
        features.push("server-aws");
    }
    if cfg!(feature = "server-gcp") {
        features.push("server-gcp");
    }
    VersionInfoDto {
        abi_version: TC_ABI_VERSION,
        ffi_version: env!("CARGO_PKG_VERSION"),
        taskchampion_version: env!("TASKCHAMPION_VERSION"),
        features,
    }
}

/// Write JSON version and feature metadata into a Rust-owned buffer.
///
/// Caller must free non-null `out_ptr` with [`crate::abi::tc_buffer_free`].
///
/// # Safety
/// `out_ptr` and `out_len` must be valid for writes. `err_ptr` and `err_len`
/// must be null or valid for writes.
#[no_mangle]
pub unsafe extern "C" fn tc_version_info(
    out_ptr: *mut *mut u8,
    out_len: *mut usize,
    err_ptr: *mut *mut u8,
    err_len: *mut usize,
) -> i32 {
    clear_out_buffer(out_ptr, out_len);
    ffi_guard(err_ptr, err_len, || {
        write_json_buffer(&version_info(), out_ptr, out_len)
    })
}
