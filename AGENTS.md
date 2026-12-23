# Agent & Contributor Guidelines (`taskchampion-go`)

Follow these conventions when writing or modifying code in this repository.

## Repository & Cross-Boundary Rules

* **Dual-mode verification:** Whenever modifying Go or FFI code, verify both `CGO_ENABLED=0` (`purego`) and `-tags taskchampion_cgo_static` with `go test` and `go vet`, plus `go test -race ./...` (which requires cgo) when changing concurrent or FFI code.
* **FFI lockstep:** Keep `rust/src/`, `internal/ffi/wire.go`, `internal/ffi/loader_purego.go`, and `internal/ffi/loader_cgo.go` in sync. Because `loader_cgo.go` is behind a build tag, always compile/test `-tags taskchampion_cgo_static` after FFI changes.
* **Generated header:** Never hand-edit `include/taskchampion_ffi.h`. Edit `rust/src/` or `rust/cbindgen.toml` and regenerate via `make headers`.
* **Tracked vs. ignored files:** Keep `rust/Cargo.lock` and `include/taskchampion_ffi.h` committed. Never commit `rust/target/`, `dist/`, or local build artifacts.
* **Upstream `taskchampion` fidelity:** Keep Go `Task` mutation semantics aligned with upstream `taskchampion::Task` (e.g., `UndoPoint` prepended before operations in `Replica.Update`, `modified` auto-updated once per snapshot unless `SetModified` is called, `end` set on `Completed`/`Deleted` and cleared on `Pending`/`Recurring`, and `tag_*`/`annotation_*`/`dep_*` property keys).

---

## Go Style & Testing Guidelines

### Baseline & Formatting

* Always run `gofmt` and `go vet` (and `go test -race ./...` when modifying concurrent code).
* Follow [Effective Go](https://go.dev/doc/effective_go) and the principles of the [Google Go Style Guide](https://google.github.io/styleguide/go/).
* Avoid unnecessary import aliases; prefer the package's natural name.
* Do not add `//nolint` directives without a concise one-line justification.
* **FFI isolation:** Keep all `unsafe.Pointer`, `uintptr`, and C-ABI memory handling strictly inside `internal/ffi`.
* **Context & lifecycle:** Accept `context.Context` as the first parameter on all `Replica` operations (never store a `ctx` on a struct), and keep `Close()` idempotent and safe to call concurrently with in-flight operations.

### Testing Philosophy

* **No assertion libraries:** Use the standard `testing` package directly. Do not introduce `testify` (`assert`/`require`) or similar assertion packages.
* **`got` and `want` (and ordering):** Always name actual and expected values `got` and `want` (and `wantErr` for expected errors). Keep **`got` before `want`** in comparisons and failure messages (e.g., `if got != want`, `t.Errorf("FuncName(...) = %v, want %v", got, want)`).
* **Failure messages:** State the call, the actual value, and the expected value (e.g., `ParseCursor(%q) = %v, want %v`). Use `t.Fatalf` when continuing the test would panic or produce noisy cascading errors; otherwise use `t.Errorf`.
* **Equality & diffs:** Prefer `slices.Equal`/`maps.Equal` for simple collections, and `github.com/google/go-cmp/cmp` for complex structs/diffs. As an intentional exception to `got`-before-`want`, pass `want` first to `cmp.Diff` so the diff reads `-want +got`:

  ```go
  if diff := cmp.Diff(want, got); diff != "" {
      t.Errorf("FuncName(...) mismatch (-want +got):\n%s", diff)
  }
  ```

  Remember that `cmp.Diff` panics on unexported struct fields unless handled explicitly (e.g., via `cmp.AllowUnexported`, `cmpopts.IgnoreUnexported`, or comparing exported accessors/DTOs).

* **Error assertions:** Assert sentinel or wrapped errors using `errors.Is` / `errors.As` (prefer `wantErr error` whenever a sentinel exists; use `wantErr bool` only when testing an arbitrary non-nil error). Avoid brittle string comparisons against error messages.
* **Lifecycle & helpers:** Prefer `t.Cleanup`, `t.TempDir`, and `t.Setenv` over package-level mutable state or `init()`. Call `t.Helper()` in all test helper functions.
* **Fakes over mocks:** Prefer real local boundaries (e.g., `httptest`, temp directories, in-memory/temp databases) or small hand-written fakes over code-generated mocks or interface bloat.

### Table-Driven Tests

* Use table-driven tests when there are 3+ input/output variations of the same behavior. Use standalone `Test*` functions when setups, lifecycles, or assertions differ significantly.
* Name the slice of test cases `tests` and iterate with `tc` (e.g., `for _, tc := range tests`).
* Execute each case in a subtest using `t.Run(tc.name, func(t *testing.T) { ... })`.

```go
func TestParseCursor(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Cursor
		wantErr error
	}{
		{
			name:  "valid token",
			input: "v1:abc",
			want:  Cursor{Version: 1, ID: "abc"},
		},
		{
			name:    "missing separator",
			input:   "v1abc",
			wantErr: ErrInvalidCursor,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCursor(tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ParseCursor(%q) error = %v, want %v", tc.input, err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ParseCursor(%q) mismatch (-want +got):\n%s", tc.input, diff)
			}
		})
	}
}
```

### Naming Conventions

#### Top-level `Test*` functions

* Functions: `Test<FuncName>`
* Methods: `Test<Type>_<Method>`
* Multi-angle or non-unit suites: `Test<Symbol>_Errors`, `Test<Symbol>_Validation`, `Test<Symbol>_Integration`, `Test<Symbol>_RoundTrip`, `Test<Symbol>_Concurrent`
* Avoid vague filler words (`TestShould...`, `TestVerify...`, `TestCase1`).

#### Table test `name` field

* Use short, lowercase, readable phrases (e.g., `"empty input"`, `"missing auth header"`). Avoid trailing periods, `"test "` prefixes, and `"should ..."` phrasing.
* Lead with the **condition**, not the expected outcome (e.g., `"nil slice"` instead of `"returns error"`).
* Keep names unique and `go test -run` friendly (avoid unnecessary regex punctuation).
* For multi-axis matrices, group by dimension with `/` (e.g., `"bearer/valid_claims"`, `"cookie/expired"`).

### Package Scope

* Use `package foo_test` (black-box) when verifying public API contracts.
* Use `package foo` (white-box) only when testing unexported helpers or internal invariants directly.

---

## Rust FFI Guardrails (`rust/`)

* **Formatting, lint, tests:** Always run `cargo fmt --manifest-path rust/Cargo.toml --check`, `cargo clippy --manifest-path rust/Cargo.toml --all-targets -- -D warnings`, and `cargo test --manifest-path rust/Cargo.toml`.
* **Panic barrier:** Wrap every `extern "C"` entrypoint in `ffi_guard`. Never allow a Rust panic to unwind across the FFI boundary.
* **Flat C ABI:** Pass and return only scalar integers and pointers—never structs by value, and keep parameter counts small for `purego` compatibility. Never use thread-local error state (`errno`-style) under Go's M:N scheduler; always use explicit error out-params.
* **Memory safety:** Always read caller input buffers through `read_slice` / `read_utf8` (never dereference a pointer when `len == 0`). All Rust-allocated output and error buffers must be freed via `tc_buffer_free`.
* **Serialized actor model:** Keep all `taskchampion::Replica` access serialized inside its dedicated per-replica worker thread (`tokio` `current_thread` runtime).
* **ABI versioning:** Increment `TC_ABI_VERSION` (and `ffi.ExpectedABIVersion` in Go) on any breaking change to exported C symbols, status codes, or wire payload schemas, and regenerate `include/taskchampion_ffi.h` with `make headers`.

---

## Versioning & Releases

* **Never tag automatically:** Always ask before creating or pushing a `v*` tag.
* **When to prompt:** After user-facing bug fixes, new public Go APIs, or Rust/FFI changes land on `main`, inspect `git log <last-tag>..HEAD` and ask whether to cut the next release tag or keep batching. Do not prompt after test-, CI-, or docs-only commits.
* **SemVer:** Use `v0.1.x` for fixes/packaging and `v0.x.0` for new features or breaking changes while `< v1.0.0`.
* **Immutable tags:** Never move, delete, or force-push a published `v*` tag (the Go module proxy caches tags immutably).
* **Pre-tag checklist:**
  1. Confirm CI is green on `main`.
  2. Bump `version` in `rust/Cargo.toml` (and update `rust/Cargo.lock`) to match the tag so `Version().FFIVersion` stays accurate.
  3. Verify `TC_ABI_VERSION` / `ffi.ExpectedABIVersion` and `include/taskchampion_ffi.h` if FFI changed.
  4. Create an annotated `vX.Y.Z` tag and push it to trigger `.github/workflows/release.yml`.
