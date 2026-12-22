use std::fs;
use std::path::Path;

fn main() {
    println!("cargo:rerun-if-changed=Cargo.lock");
    let version = resolve_taskchampion_version().unwrap_or_else(|| "unknown".to_string());
    println!("cargo:rustc-env=TASKCHAMPION_VERSION={version}");
}

fn resolve_taskchampion_version() -> Option<String> {
    let lock_path = Path::new("Cargo.lock");
    let content = fs::read_to_string(lock_path).ok()?;
    let mut in_taskchampion = false;
    for line in content.lines() {
        let trimmed = line.trim();
        if trimmed == "[[package]]" {
            in_taskchampion = false;
        } else if trimmed == r#"name = "taskchampion""# {
            in_taskchampion = true;
        } else if in_taskchampion {
            if let Some(rest) = trimmed.strip_prefix(r#"version = ""#) {
                if let Some(ver) = rest.strip_suffix('"') {
                    return Some(ver.to_string());
                }
            }
        }
    }
    None
}
