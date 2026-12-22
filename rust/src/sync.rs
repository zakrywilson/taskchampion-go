#[cfg(feature = "server-local")]
use std::path::PathBuf;

use serde::Deserialize;
use taskchampion::ServerConfig;

use crate::abi::TcError;
#[cfg(feature = "server-sync")]
use crate::operations::parse_uuid;

#[derive(Debug, Deserialize)]
#[serde(tag = "type", rename_all = "snake_case")]
pub enum ServerConfigDto {
    Local {
        server_dir: String,
    },
    SyncServer {
        origin: String,
        client_id: String,
        encryption_secret: Vec<u8>,
    },
    Aws {
        #[serde(default)]
        region: String,
        bucket: String,
        #[serde(default)]
        encryption_secret: Vec<u8>,
        #[serde(default)]
        access_key_id: String,
        #[serde(default)]
        secret_access_key: String,
        #[serde(default)]
        #[allow(dead_code)]
        session_token: String,
        #[serde(default)]
        use_default_creds: bool,
    },
    Gcp {
        bucket: String,
        #[serde(default)]
        encryption_secret: Vec<u8>,
        #[serde(default)]
        credential_path: String,
    },
}

impl ServerConfigDto {
    pub fn into_server_config(self) -> Result<ServerConfig, TcError> {
        match self {
            ServerConfigDto::Local { server_dir } => {
                #[cfg(feature = "server-local")]
                {
                    if server_dir.is_empty() {
                        return Err(TcError::invalid_argument("server_dir must not be empty"));
                    }
                    Ok(ServerConfig::Local {
                        server_dir: PathBuf::from(server_dir),
                    })
                }
                #[cfg(not(feature = "server-local"))]
                {
                    let _ = server_dir;
                    Err(TcError::unsupported(
                        "server-local feature is not enabled in this build",
                    ))
                }
            }
            ServerConfigDto::SyncServer {
                origin,
                client_id,
                encryption_secret,
            } => {
                #[cfg(feature = "server-sync")]
                {
                    if origin.is_empty() {
                        return Err(TcError::invalid_argument("origin must not be empty"));
                    }
                    Ok(ServerConfig::Remote {
                        url: origin,
                        client_id: parse_uuid(&client_id)?,
                        encryption_secret,
                    })
                }
                #[cfg(not(feature = "server-sync"))]
                {
                    let _ = (origin, client_id, encryption_secret);
                    Err(TcError::unsupported(
                        "server-sync feature is not enabled in this build",
                    ))
                }
            }
            ServerConfigDto::Aws {
                region,
                bucket,
                encryption_secret,
                access_key_id,
                secret_access_key,
                session_token: _,
                use_default_creds,
            } => {
                #[cfg(feature = "server-aws")]
                {
                    use taskchampion::server::AwsCredentials;
                    if bucket.is_empty() {
                        return Err(TcError::invalid_argument("AWS bucket must not be empty"));
                    }
                    let credentials = if use_default_creds
                        || (access_key_id.is_empty() && secret_access_key.is_empty())
                    {
                        AwsCredentials::Default
                    } else {
                        AwsCredentials::AccessKey {
                            access_key_id,
                            secret_access_key,
                        }
                    };
                    let region_opt = if region.is_empty() {
                        None
                    } else {
                        Some(region)
                    };
                    Ok(ServerConfig::Aws {
                        region: region_opt,
                        bucket,
                        endpoint_url: None,
                        force_path_style: false,
                        credentials,
                        encryption_secret,
                    })
                }
                #[cfg(not(feature = "server-aws"))]
                {
                    let _ = (
                        region,
                        bucket,
                        encryption_secret,
                        access_key_id,
                        secret_access_key,
                        use_default_creds,
                    );
                    Err(TcError::unsupported(
                        "server-aws feature is not enabled in this build",
                    ))
                }
            }
            ServerConfigDto::Gcp {
                bucket,
                encryption_secret,
                credential_path,
            } => {
                #[cfg(feature = "server-gcp")]
                {
                    if bucket.is_empty() {
                        return Err(TcError::invalid_argument("GCP bucket must not be empty"));
                    }
                    let cred_opt = if credential_path.is_empty() {
                        None
                    } else {
                        Some(credential_path)
                    };
                    Ok(ServerConfig::Gcp {
                        bucket,
                        credential_path: cred_opt,
                        encryption_secret,
                    })
                }
                #[cfg(not(feature = "server-gcp"))]
                {
                    let _ = (bucket, encryption_secret, credential_path);
                    Err(TcError::unsupported(
                        "server-gcp feature is not enabled in this build",
                    ))
                }
            }
        }
    }
}
