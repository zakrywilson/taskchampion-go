use std::collections::HashMap;

use serde::{Deserialize, Serialize};
use taskchampion::{utc_timestamp, Operation, Operations, Uuid};

use crate::abi::TcError;

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(tag = "type", rename_all = "snake_case")]
pub enum OperationDto {
    Create {
        uuid: String,
    },
    Delete {
        uuid: String,
        #[serde(default)]
        old_task: HashMap<String, String>,
    },
    Update {
        uuid: String,
        property: String,
        #[serde(default)]
        old_value: Option<String>,
        #[serde(default)]
        value: Option<String>,
        timestamp: i64,
        #[serde(default, skip_serializing_if = "is_zero_u32")]
        timestamp_nanos: u32,
    },
    UndoPoint,
}

fn is_zero_u32(v: &u32) -> bool {
    *v == 0
}

impl From<&Operation> for OperationDto {
    fn from(op: &Operation) -> Self {
        match op {
            Operation::Create { uuid } => Self::Create {
                uuid: uuid.hyphenated().to_string(),
            },
            Operation::Delete { uuid, old_task } => Self::Delete {
                uuid: uuid.hyphenated().to_string(),
                old_task: old_task.clone(),
            },
            Operation::Update {
                uuid,
                property,
                old_value,
                value,
                timestamp,
            } => Self::Update {
                uuid: uuid.hyphenated().to_string(),
                property: property.clone(),
                old_value: old_value.clone(),
                value: value.clone(),
                timestamp: timestamp.timestamp(),
                timestamp_nanos: timestamp.timestamp_subsec_nanos(),
            },
            Operation::UndoPoint => Self::UndoPoint,
        }
    }
}

impl TryFrom<OperationDto> for Operation {
    type Error = TcError;

    fn try_from(dto: OperationDto) -> Result<Self, Self::Error> {
        match dto {
            OperationDto::Create { uuid } => Ok(Operation::Create {
                uuid: parse_uuid(&uuid)?,
            }),
            OperationDto::Delete { uuid, old_task } => Ok(Operation::Delete {
                uuid: parse_uuid(&uuid)?,
                old_task,
            }),
            OperationDto::Update {
                uuid,
                property,
                old_value,
                value,
                timestamp,
                timestamp_nanos,
            } => {
                let ts = if timestamp_nanos == 0 {
                    utc_timestamp(timestamp)
                } else {
                    taskchampion::chrono::DateTime::from_timestamp(timestamp, timestamp_nanos)
                        .ok_or_else(|| {
                            TcError::invalid_argument(format!(
                                "invalid timestamp ({timestamp}, {timestamp_nanos})"
                            ))
                        })?
                };
                Ok(Operation::Update {
                    uuid: parse_uuid(&uuid)?,
                    property,
                    old_value,
                    value,
                    timestamp: ts,
                })
            }
            OperationDto::UndoPoint => Ok(Operation::UndoPoint),
        }
    }
}

pub fn parse_uuid(s: &str) -> Result<Uuid, TcError> {
    Uuid::parse_str(s).map_err(|e| TcError::invalid_argument(format!("invalid UUID {s:?}: {e}")))
}

pub fn operations_to_dto(ops: &Operations) -> Vec<OperationDto> {
    ops.iter().map(OperationDto::from).collect()
}

pub fn operations_from_json(json: &[u8]) -> Result<Operations, TcError> {
    let dtos: Vec<OperationDto> = serde_json::from_slice(json)?;
    let mut ops = Operations::new();
    for dto in dtos {
        ops.push(Operation::try_from(dto)?);
    }
    Ok(ops)
}
