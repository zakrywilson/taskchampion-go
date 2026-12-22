package taskchampion

import (
	"context"
	"errors"
	"fmt"

	"github.com/zakrywilson/taskchampion-go/internal/ffi"
)

// Sentinel errors returned by taskchampion operations. Use errors.Is to match.
var (
	ErrClosed             = errors.New("taskchampion: replica is closed")
	ErrNotFound           = errors.New("taskchampion: not found")
	ErrInvalidArgument    = errors.New("taskchampion: invalid argument")
	ErrInvalidUUID        = errors.New("taskchampion: invalid UUID")
	ErrInvalidTag         = errors.New("taskchampion: invalid tag")
	ErrStorage            = errors.New("taskchampion: storage error")
	ErrSync               = errors.New("taskchampion: sync error")
	ErrServer             = errors.New("taskchampion: server error")
	ErrUnsupportedBackend = errors.New("taskchampion: unsupported server backend")
	ErrABIMismatch        = errors.New("taskchampion: FFI ABI version mismatch")
	ErrLibraryNotFound    = errors.New("taskchampion: FFI library not found")
	ErrPanic              = errors.New("taskchampion: Rust panic caught at FFI boundary")
)

// Error provides structured details about a failed taskchampion operation while
// unwrapping to one of the package sentinel errors.
type Error struct {
	Op       string
	Code     int32
	Message  string
	Sentinel error
}

func (e *Error) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("taskchampion %s: %s", e.Op, e.Message)
	}
	if e.Sentinel != nil {
		return fmt.Sprintf("taskchampion %s: %s", e.Op, e.Sentinel.Error())
	}
	return fmt.Sprintf("taskchampion %s: error code %d", e.Op, e.Code)
}

func (e *Error) Unwrap() error {
	return e.Sentinel
}

func mapFFIError(ctx context.Context, op string, err error) error {
	if err == nil {
		return nil
	}

	var abiErr *ffi.ABIMismatchError
	if errors.As(err, &abiErr) {
		return &Error{
			Op:       op,
			Message:  abiErr.Error(),
			Sentinel: ErrABIMismatch,
		}
	}

	var notFoundErr *ffi.ErrLibraryNotFound
	if errors.As(err, &notFoundErr) {
		return &Error{
			Op:       op,
			Message:  notFoundErr.Error(),
			Sentinel: ErrLibraryNotFound,
		}
	}

	var statusErr *ffi.StatusError
	if errors.As(err, &statusErr) {
		if statusErr.Code == ffi.StatusCancelled {
			if ctx != nil && ctx.Err() != nil {
				return ctx.Err()
			}
			return context.Canceled
		}
		return &Error{
			Op:       op,
			Code:     statusErr.Code,
			Message:  statusErr.Message,
			Sentinel: statusCodeToSentinel(statusErr.Code),
		}
	}

	return &Error{
		Op:      op,
		Message: err.Error(),
	}
}

func statusCodeToSentinel(code int32) error {
	switch code {
	case ffi.StatusInvalidArgument:
		return ErrInvalidArgument
	case ffi.StatusInvalidHandle, ffi.StatusClosed:
		return ErrClosed
	case ffi.StatusNotFound:
		return ErrNotFound
	case ffi.StatusStorage:
		return ErrStorage
	case ffi.StatusSync:
		return ErrSync
	case ffi.StatusServer:
		return ErrServer
	case ffi.StatusUnsupported:
		return ErrUnsupportedBackend
	case ffi.StatusCancelled:
		return context.Canceled
	case ffi.StatusPanic:
		return ErrPanic
	default:
		return nil
	}
}
