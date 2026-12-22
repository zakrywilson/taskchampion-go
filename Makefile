RUST_MANIFEST := rust/Cargo.toml
RUST_TARGET_DIR := rust/target
HEADER := include/taskchampion_ffi.h
FEATURES ?=
CARGO_FEATURES_FLAG := $(if $(strip $(FEATURES)),--features "$(FEATURES)",)

UNAME_S := $(shell uname -s)
ifeq ($(UNAME_S),Darwin)
  LIB_NAME := libtaskchampion_ffi.dylib
else ifneq (,$(findstring MINGW,$(UNAME_S)))
  LIB_NAME := taskchampion_ffi.dll
else ifneq (,$(findstring MSYS,$(UNAME_S)))
  LIB_NAME := taskchampion_ffi.dll
else
  LIB_NAME := libtaskchampion_ffi.so
endif

DEBUG_LIB := $(CURDIR)/$(RUST_TARGET_DIR)/debug/$(LIB_NAME)
RELEASE_LIB := $(CURDIR)/$(RUST_TARGET_DIR)/release/$(LIB_NAME)
DEBUG_STATIC_LIB := $(CURDIR)/$(RUST_TARGET_DIR)/debug/libtaskchampion_ffi.a
RELEASE_STATIC_LIB := $(CURDIR)/$(RUST_TARGET_DIR)/release/libtaskchampion_ffi.a

.PHONY: build-rust build-rust-release headers \
        test-rust test-go test-go-cgo test-race test clean fmt clippy

build-rust:
	cargo build --manifest-path $(RUST_MANIFEST) $(CARGO_FEATURES_FLAG)

build-rust-release:
	cargo build --release --manifest-path $(RUST_MANIFEST) $(CARGO_FEATURES_FLAG)

headers:
	mkdir -p include
	cbindgen --config rust/cbindgen.toml --crate taskchampion-ffi --output $(HEADER) rust

fmt:
	cargo fmt --manifest-path $(RUST_MANIFEST) --check

clippy:
	cargo clippy --manifest-path $(RUST_MANIFEST) --all-targets -- -D warnings

test-rust:
	cargo test --manifest-path $(RUST_MANIFEST) $(CARGO_FEATURES_FLAG)

test-go: build-rust
	CGO_ENABLED=0 TASKCHAMPION_FFI_LIB="$(DEBUG_LIB)" go test -v ./...

test-go-cgo: build-rust
	CGO_LDFLAGS="$(DEBUG_STATIC_LIB)" go test -tags taskchampion_cgo_static -v ./...

test-race: build-rust
	TASKCHAMPION_FFI_LIB="$(DEBUG_LIB)" go test -race -count=3 ./...

test: test-rust test-go test-race test-go-cgo

clean:
	cargo clean --manifest-path $(RUST_MANIFEST)
