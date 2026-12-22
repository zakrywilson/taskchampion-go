package taskchampion

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zakrywilson/taskchampion-go/internal/ffi"
)

func TestMapFFIError(t *testing.T) {
	bgCtx := context.Background()
	dlCtx, cancel := context.WithDeadline(bgCtx, time.Now().Add(-time.Second))
	t.Cleanup(cancel)

	tests := []struct {
		name    string
		ctx     context.Context
		input   error
		wantErr error
	}{
		{
			name:    "abi mismatch",
			ctx:     bgCtx,
			input:   &ffi.ABIMismatchError{Expected: 1, Actual: 2, Path: "/lib.so"},
			wantErr: ErrABIMismatch,
		},
		{
			name:    "library not found",
			ctx:     bgCtx,
			input:   &ffi.ErrLibraryNotFound{Searched: []string{"/lib.so"}},
			wantErr: ErrLibraryNotFound,
		},
		{
			name:    "invalid argument",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusInvalidArgument, Message: "bad arg"},
			wantErr: ErrInvalidArgument,
		},
		{
			name:    "invalid handle",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusInvalidHandle, Message: "bad handle"},
			wantErr: ErrClosed,
		},
		{
			name:    "closed",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusClosed, Message: "closed"},
			wantErr: ErrClosed,
		},
		{
			name:    "not found",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusNotFound, Message: "missing"},
			wantErr: ErrNotFound,
		},
		{
			name:    "storage",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusStorage, Message: "readonly db"},
			wantErr: ErrStorage,
		},
		{
			name:    "sync",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusSync, Message: "out of sync"},
			wantErr: ErrSync,
		},
		{
			name:    "server",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusServer, Message: "500"},
			wantErr: ErrServer,
		},
		{
			name:    "unsupported backend",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusUnsupported, Message: "no aws"},
			wantErr: ErrUnsupportedBackend,
		},
		{
			name:    "panic",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusPanic, Message: "panic"},
			wantErr: ErrPanic,
		},
		{
			name:    "cancelled without ctx error",
			ctx:     bgCtx,
			input:   &ffi.StatusError{Code: ffi.StatusCancelled, Message: "cancelled"},
			wantErr: context.Canceled,
		},
		{
			name:    "cancelled with expired deadline",
			ctx:     dlCtx,
			input:   &ffi.StatusError{Code: ffi.StatusCancelled, Message: "cancelled"},
			wantErr: context.DeadlineExceeded,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mapFFIError(tc.ctx, "test_op", tc.input)
			if !errors.Is(got, tc.wantErr) {
				t.Fatalf("mapFFIError(%v) = %v, want %v", tc.input, got, tc.wantErr)
			}
			if got.Error() == "" {
				t.Errorf("mapFFIError(%v).Error() = %q, want non-empty string", tc.input, got.Error())
			}
		})
	}
}

func TestError_Error(t *testing.T) {
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{
			name: "message fallback to sentinel",
			err:  &Error{Op: "op", Sentinel: ErrStorage},
			want: "storage error",
		},
		{
			name: "message fallback to code",
			err:  &Error{Op: "op", Code: 99},
			want: "99",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.err.Error()
			if !strings.Contains(got, tc.want) {
				t.Errorf("(%+v).Error() = %q, want substring %q", tc.err, got, tc.want)
			}
		})
	}
}
