use std::collections::BTreeMap;

use serde::Serialize;
use taskchampion::WorkingSet;

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct WorkingSetDto {
    pub items: BTreeMap<usize, String>,
}

impl From<&WorkingSet> for WorkingSetDto {
    fn from(ws: &WorkingSet) -> Self {
        let items = ws
            .iter()
            .map(|(idx, uuid)| (idx, uuid.hyphenated().to_string()))
            .collect();
        Self { items }
    }
}
