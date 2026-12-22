package ffi

import (
	"bytes"
	"strconv"
)

// ByteArray marshals a byte slice as a JSON array of unsigned integers rather
// than Go's default base64 string, matching Rust serde_json's Vec<u8> format.
type ByteArray []byte

// MarshalJSON encodes ByteArray as a JSON number array (e.g. [1,2,3]).
func (b ByteArray) MarshalJSON() ([]byte, error) {
	if b == nil {
		return []byte("[]"), nil
	}
	var buf bytes.Buffer
	buf.Grow(len(b)*4 + 2)
	buf.WriteByte('[')
	for i, v := range b {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(strconv.Itoa(int(v)))
	}
	buf.WriteByte(']')
	return buf.Bytes(), nil
}

// WireVersionInfo mirrors the Rust VersionInfo JSON payload.
type WireVersionInfo struct {
	ABIVersion          uint32   `json:"abi_version"`
	FFIVersion          string   `json:"ffi_version"`
	TaskChampionVersion string   `json:"taskchampion_version"`
	Features            []string `json:"features"`
}

// WireTaskData mirrors the Rust TaskData JSON payload.
type WireTaskData struct {
	UUID       string            `json:"uuid"`
	Properties map[string]string `json:"properties"`
}

// WireOperation mirrors the Rust Operation JSON payload.
type WireOperation struct {
	Type           string            `json:"type"`
	UUID           string            `json:"uuid,omitempty"`
	Property       string            `json:"property,omitempty"`
	OldValue       *string           `json:"old_value,omitempty"`
	Value          *string           `json:"value,omitempty"`
	Timestamp      *int64            `json:"timestamp,omitempty"`
	TimestampNanos uint32            `json:"timestamp_nanos,omitempty"`
	OldTask        map[string]string `json:"old_task,omitempty"`
}

// WireWorkingSet mirrors the Rust WorkingSet JSON payload.
type WireWorkingSet struct {
	Items map[int]string `json:"items"`
}

// WireDependencyMap mirrors the Rust DependencyMap JSON payload.
type WireDependencyMap struct {
	Dependencies map[string][]string `json:"dependencies"`
	Dependents   map[string][]string `json:"dependents"`
}

// WireServerConfig mirrors the Rust ServerConfig tagged union JSON payload.
type WireServerConfig struct {
	Type             string    `json:"type"`
	ServerDir        string    `json:"server_dir,omitempty"`
	Origin           string    `json:"origin,omitempty"`
	ClientID         string    `json:"client_id,omitempty"`
	EncryptionSecret ByteArray `json:"encryption_secret,omitempty"`
	Region           string    `json:"region,omitempty"`
	Bucket           string    `json:"bucket,omitempty"`
	AccessKeyID      string    `json:"access_key_id,omitempty"`
	SecretAccessKey  string    `json:"secret_access_key,omitempty"`
	SessionToken     string    `json:"session_token,omitempty"`
	UseDefaultCreds  bool      `json:"use_default_creds,omitempty"`
	CredentialPath   string    `json:"credential_path,omitempty"`
}
