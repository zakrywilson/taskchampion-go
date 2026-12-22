// Package taskchampion provides an idiomatic, goroutine-safe Go client over
// the Rust taskchampion v3.x library.
package taskchampion

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/zakrywilson/taskchampion-go/internal/ffi"
)

var (
	driverMu      sync.Mutex
	defaultDriver ffi.Driver
)

// LoadLibrary explicitly loads the taskchampion_ffi shared library from path
// and verifies its C-ABI version handshake.
func LoadLibrary(path string) error {
	driverMu.Lock()
	defer driverMu.Unlock()
	drv, err := ffi.Load(path)
	if err != nil {
		return mapFFIError(context.Background(), "load_library", err)
	}
	defaultDriver = drv
	return nil
}

func getDriver(explicitPath string) (ffi.Driver, error) {
	driverMu.Lock()
	defer driverMu.Unlock()
	if explicitPath != "" {
		drv, err := ffi.Load(explicitPath)
		if err != nil {
			return nil, mapFFIError(context.Background(), "load_library", err)
		}
		return drv, nil
	}
	if defaultDriver != nil {
		return defaultDriver, nil
	}
	drv, err := ffi.Load("")
	if err != nil {
		return nil, mapFFIError(context.Background(), "load_library", err)
	}
	defaultDriver = drv
	return drv, nil
}

// Version returns ABI, FFI shim, and upstream TaskChampion version metadata
// reported by the loaded Rust library.
func Version() (VersionInfo, error) {
	drv, err := getDriver("")
	if err != nil {
		return VersionInfo{}, err
	}
	raw, err := drv.VersionInfo()
	if err != nil {
		return VersionInfo{}, mapFFIError(context.Background(), "version", err)
	}
	var wire ffi.WireVersionInfo
	if err := json.Unmarshal(raw, &wire); err != nil {
		return VersionInfo{}, &Error{Op: "version", Message: err.Error()}
	}
	return VersionInfo{
		ABIVersion:          wire.ABIVersion,
		FFIVersion:          wire.FFIVersion,
		TaskChampionVersion: wire.TaskChampionVersion,
		Features:            wire.Features,
	}, nil
}

type openConfig struct {
	accessMode      AccessMode
	createIfMissing bool
	libraryPath     string
}

// OpenOption configures OpenOnDisk or OpenInMemory.
type OpenOption func(*openConfig)

// WithAccessMode sets the SQLite access mode for OpenOnDisk.
func WithAccessMode(mode AccessMode) OpenOption {
	return func(c *openConfig) {
		c.accessMode = mode
	}
}

// WithCreateIfMissing controls whether OpenOnDisk creates a new database when
// none exists at dir.
func WithCreateIfMissing(create bool) OpenOption {
	return func(c *openConfig) {
		c.createIfMissing = create
	}
}

// WithLibraryPath overrides the shared library path used for this Replica.
func WithLibraryPath(path string) OpenOption {
	return func(c *openConfig) {
		c.libraryPath = path
	}
}

func defaultOpenConfig(opts []OpenOption) openConfig {
	cfg := openConfig{
		accessMode:      AccessModeReadWrite,
		createIfMissing: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}
