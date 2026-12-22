# taskchampion-go

A Go library (package `taskchampion`) bridging the Rust [`taskchampion`](https://crates.io/crates/taskchampion) (v3.x) core library to Go for downstream TUIs, CLIs, and servers.

## Features

- **Zero-cgo by default (`purego`)**: runs with `CGO_ENABLED=0` over a flat, versioned Rust `cdylib` C-ABI shim (`libtaskchampion_ffi.{so,dylib}` / `taskchampion_ffi.dll`).
- **Optional static linking**: pass `-tags taskchampion_cgo_static` with `CGO_LDFLAGS` pointing to `libtaskchampion_ffi.a` to link statically with no `pkg-config` dependency.
- **Bundled SQLite**: compiled with the `bundled` Cargo feature by default (no external `libsqlite3` runtime dependency).
- **Concurrency-safe `*Replica`**: every opened `Replica` runs on a dedicated Rust worker thread with a single-threaded Tokio runtime, strictly serializing reads, mutations, and syncs across concurrent goroutines.
- **Context-aware cancellation**: `Replica.Sync` propagates `context.Context` cancellation to the Rust worker via `tc_replica_cancel` (no Rust-to-Go callbacks).
- **Idiomatic Go API**: `Replica`, `Task`, `TaskData`, `Operations`, `WorkingSet`, `DependencyMap`, `Status`, `Tag`, `Annotation`, `ServerConfig`, typed sentinel errors (`errors.Is`), and the `Replica.Update` helper.

## Installation

```bash
go get github.com/zakrywilson/taskchampion-go
```

### Native Library (`libtaskchampion_ffi`)

For the default `purego` mode, install a prebuilt shared library matching your platform and ABI version:

```bash
./scripts/install-lib.sh --version v0.1.0
```

Or build from source (requires [`mise`](https://mise.jdx.dev/) or `go`, `rust`, and `cbindgen`):

```bash
mise install
mise exec -- make build-rust-release
```

### Library Discovery Order (`purego`)

1. Explicit path via `taskchampion.LoadLibrary(path)` or `taskchampion.WithLibraryPath(path)`
2. `TASKCHAMPION_FFI_LIB` environment variable
3. Same directory as the running executable (`<exe_dir>/<libname>`)
4. User cache directory (`$XDG_CACHE_HOME/taskchampion-go/abi-v1/<libname>` or platform equivalent)
5. OS default dynamic loader search path (`libtaskchampion_ffi.so`, `libtaskchampion_ffi.dylib`, `taskchampion_ffi.dll`)

### Optional Static CGO Linking

Build the Rust static library and pass its path via `CGO_LDFLAGS` with the `taskchampion_cgo_static` build tag (no `pkg-config` required):

```bash
make build-rust-release
CGO_LDFLAGS="$PWD/rust/target/release/libtaskchampion_ffi.a" go test -tags taskchampion_cgo_static -v ./...
```

### Optional Cloud Sync Backends

`bundled`, `server-local`, and `server-sync` are enabled by default. To enable AWS S3 or GCP Cloud Storage support:

```bash
make build-rust-release FEATURES="bundled server-local server-sync server-aws server-gcp"
```

Requesting a backend that was not compiled into the Rust library returns `taskchampion.ErrUnsupportedBackend`.

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/zakrywilson/taskchampion-go"
)

func main() {
	ctx := context.Background()
	replica, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer replica.Close()

	id := taskchampion.NewUUID()
	if err := replica.Update(ctx, func(ops *taskchampion.Operations) error {
		task, err := taskchampion.CreateTask(id, ops)
		if err != nil {
			return err
		}
		task.SetStatus(taskchampion.StatusPending, ops)
		task.SetDescription("Buy milk", ops)
		return nil
	}); err != nil {
		log.Fatal(err)
	}

	task, err := replica.GetTask(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s: %s (%s)\n", task.UUID(), task.Description(), task.Status())
}
```

See [examples/basic/main.go](examples/basic/main.go) and [examples/sync/main.go](examples/sync/main.go) for runnable examples.

## Thread Safety & Undo Semantics

- A `*Replica` is safe to share across goroutines. Every call is serialized inside the replica's dedicated Rust worker thread.
- `Close()` is idempotent and cancels any in-flight `Sync` before shutting down the worker thread.
- `*Task` and `*TaskData` are lightweight in-memory snapshots with no Rust handle and can be safely passed between goroutines (e.g., Bubble Tea messages).
- `Replica.Update(ctx, fn)` prepends an `UndoPoint` before the batch returned by `fn` (matching TaskChampion's undo model), so calling `GetUndoOperations` followed by `CommitReversedOperations` cleanly rolls back the batch.

## Development & Testing

```bash
make fmt
make clippy
make test-rust
make headers
make test-go
make test-race
make test-go-cgo
```

## License

MIT — Copyright (c) 2026 Zach Wilson.
