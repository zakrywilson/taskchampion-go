use std::collections::HashMap;

use serde::{Deserialize, Serialize};
use taskchampion::{Task, TaskData};

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct TaskDataDto {
    pub uuid: String,
    pub properties: HashMap<String, String>,
}

impl From<&TaskData> for TaskDataDto {
    fn from(data: &TaskData) -> Self {
        let properties = data
            .iter()
            .map(|(k, v)| (k.clone(), v.clone()))
            .collect::<HashMap<_, _>>();
        Self {
            uuid: data.get_uuid().hyphenated().to_string(),
            properties,
        }
    }
}

impl From<Task> for TaskDataDto {
    fn from(task: Task) -> Self {
        let data = task.into_task_data();
        Self::from(&data)
    }
}
