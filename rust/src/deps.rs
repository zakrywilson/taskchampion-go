use std::collections::HashMap;

use serde::Serialize;
use taskchampion::{DependencyMap, Uuid};

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct DependencyMapDto {
    pub dependencies: HashMap<String, Vec<String>>,
    pub dependents: HashMap<String, Vec<String>>,
}

impl DependencyMapDto {
    pub fn from_depmap(dm: &DependencyMap, uuids: &[Uuid]) -> Self {
        let mut dependencies: HashMap<String, Vec<String>> = HashMap::new();
        let mut dependents: HashMap<String, Vec<String>> = HashMap::new();

        for &u in uuids {
            let key = u.hyphenated().to_string();
            let deps: Vec<String> = dm
                .dependencies(u)
                .map(|d| d.hyphenated().to_string())
                .collect();
            if !deps.is_empty() {
                dependencies.insert(key.clone(), deps);
            }
            let rev: Vec<String> = dm
                .dependents(u)
                .map(|d| d.hyphenated().to_string())
                .collect();
            if !rev.is_empty() {
                dependents.insert(key, rev);
            }
        }

        Self {
            dependencies,
            dependents,
        }
    }
}
