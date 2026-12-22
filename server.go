package taskchampion

import (
	"fmt"

	"github.com/zakrywilson/taskchampion-go/internal/ffi"
)

// ServerConfig configures the sync backend used by Replica.Sync.
type ServerConfig interface {
	toWire() (ffi.WireServerConfig, error)
}

// SyncOptions configures Replica.Sync behavior.
type SyncOptions struct {
	// AvoidSnapshots requests that the server skip generating snapshots if
	// supported by the backend.
	AvoidSnapshots bool
}

type localServerConfig struct {
	serverDir string
}

// LocalServer configures synchronization against a local filesystem directory
// (requires the Rust `server-local` Cargo feature, enabled by default).
func LocalServer(serverDir string) ServerConfig {
	return &localServerConfig{serverDir: serverDir}
}

func (c *localServerConfig) toWire() (ffi.WireServerConfig, error) {
	if c.serverDir == "" {
		return ffi.WireServerConfig{}, fmt.Errorf("%w: serverDir must not be empty", ErrInvalidArgument)
	}
	return ffi.WireServerConfig{
		Type:      "local",
		ServerDir: c.serverDir,
	}, nil
}

type syncServerConfig struct {
	origin           string
	clientID         string
	encryptionSecret []byte
}

// SyncServer configures synchronization against a taskchampion-sync-server
// instance (requires the Rust `server-sync` Cargo feature, enabled by default).
func SyncServer(origin, clientID string, encryptionSecret []byte) ServerConfig {
	secret := make([]byte, len(encryptionSecret))
	copy(secret, encryptionSecret)
	return &syncServerConfig{
		origin:           origin,
		clientID:         clientID,
		encryptionSecret: secret,
	}
}

func (c *syncServerConfig) toWire() (ffi.WireServerConfig, error) {
	if c.origin == "" {
		return ffi.WireServerConfig{}, fmt.Errorf("%w: origin must not be empty", ErrInvalidArgument)
	}
	if err := ValidateUUID(c.clientID); err != nil {
		return ffi.WireServerConfig{}, err
	}
	secret := make([]byte, len(c.encryptionSecret))
	copy(secret, c.encryptionSecret)
	return ffi.WireServerConfig{
		Type:             "sync_server",
		Origin:           c.origin,
		ClientID:         c.clientID,
		EncryptionSecret: secret,
	}, nil
}

// AWSConfig configures synchronization against AWS S3 (requires building the
// Rust library with the `server-aws` Cargo feature).
type AWSConfig struct {
	Region           string
	Bucket           string
	EncryptionSecret []byte
	AccessKeyID      string
	SecretAccessKey  string
	SessionToken     string
	UseDefaultCreds  bool
}

type awsServerConfig struct {
	cfg AWSConfig
}

// AWSServer configures synchronization against AWS S3.
func AWSServer(cfg AWSConfig) ServerConfig {
	cp := cfg
	if cfg.EncryptionSecret != nil {
		cp.EncryptionSecret = make([]byte, len(cfg.EncryptionSecret))
		copy(cp.EncryptionSecret, cfg.EncryptionSecret)
	}
	return &awsServerConfig{cfg: cp}
}

func (c *awsServerConfig) toWire() (ffi.WireServerConfig, error) {
	if c.cfg.Region == "" || c.cfg.Bucket == "" {
		return ffi.WireServerConfig{}, fmt.Errorf("%w: AWS region and bucket must not be empty", ErrInvalidArgument)
	}
	secret := make([]byte, len(c.cfg.EncryptionSecret))
	copy(secret, c.cfg.EncryptionSecret)
	return ffi.WireServerConfig{
		Type:             "aws",
		Region:           c.cfg.Region,
		Bucket:           c.cfg.Bucket,
		EncryptionSecret: secret,
		AccessKeyID:      c.cfg.AccessKeyID,
		SecretAccessKey:  c.cfg.SecretAccessKey,
		SessionToken:     c.cfg.SessionToken,
		UseDefaultCreds:  c.cfg.UseDefaultCreds,
	}, nil
}

// GCPConfig configures synchronization against Google Cloud Storage (requires
// building the Rust library with the `server-gcp` Cargo feature).
type GCPConfig struct {
	Bucket           string
	EncryptionSecret []byte
	CredentialPath   string
}

type gcpServerConfig struct {
	cfg GCPConfig
}

// GCPServer configures synchronization against Google Cloud Storage.
func GCPServer(cfg GCPConfig) ServerConfig {
	cp := cfg
	if cfg.EncryptionSecret != nil {
		cp.EncryptionSecret = make([]byte, len(cfg.EncryptionSecret))
		copy(cp.EncryptionSecret, cfg.EncryptionSecret)
	}
	return &gcpServerConfig{cfg: cp}
}

func (c *gcpServerConfig) toWire() (ffi.WireServerConfig, error) {
	if c.cfg.Bucket == "" {
		return ffi.WireServerConfig{}, fmt.Errorf("%w: GCP bucket must not be empty", ErrInvalidArgument)
	}
	secret := make([]byte, len(c.cfg.EncryptionSecret))
	copy(secret, c.cfg.EncryptionSecret)
	return ffi.WireServerConfig{
		Type:             "gcp",
		Bucket:           c.cfg.Bucket,
		EncryptionSecret: secret,
		CredentialPath:   c.cfg.CredentialPath,
	}, nil
}
