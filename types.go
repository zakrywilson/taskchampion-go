package taskchampion

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// AccessMode controls whether an on-disk SQLite replica is opened read-write
// or read-only.
type AccessMode int32

const (
	AccessModeReadWrite AccessMode = 0
	AccessModeReadOnly  AccessMode = 1
)

// Status represents a TaskChampion task status.
type Status string

const (
	StatusPending   Status = "pending"
	StatusCompleted Status = "completed"
	StatusDeleted   Status = "deleted"
	StatusRecurring Status = "recurring"
	StatusUnknown   Status = "unknown"
)

// String returns the canonical TaskChampion status string.
func (s Status) String() string {
	return string(s)
}

// ParseStatus converts a raw taskmap status string into a Status.
// Unrecognized values map to StatusUnknown.
func ParseStatus(raw string) Status {
	switch raw {
	case "pending":
		return StatusPending
	case "completed":
		return StatusCompleted
	case "deleted":
		return StatusDeleted
	case "recurring":
		return StatusRecurring
	default:
		return StatusUnknown
	}
}

const invalidTagFirstChars = "+-*/()<>^!%=~"

var syntheticTags = map[string]struct{}{
	"WAITING":   {},
	"ACTIVE":    {},
	"PENDING":   {},
	"COMPLETED": {},
	"DELETED":   {},
	"BLOCKED":   {},
	"UNBLOCKED": {},
	"BLOCKING":  {},
}

// Tag represents a validated TaskChampion user or synthetic tag.
type Tag struct {
	name      string
	synthetic bool
}

// NewTag validates and constructs a Tag using TaskChampion's exact rules.
//
// All-ASCII-uppercase values are reserved for synthetic tags (WAITING, ACTIVE,
// PENDING, COMPLETED, DELETED, BLOCKED, UNBLOCKED, BLOCKING). User tags must
// be non-empty, contain no whitespace, must not start with a digit or any of
// `+-*/()<>^!%=~`, and must not contain `:` after the first character.
func NewTag(name string) (Tag, error) {
	if name == "" {
		return Tag{}, fmt.Errorf("%w: %q", ErrInvalidTag, name)
	}

	allASCIIUpper := true
	for _, r := range name {
		if r < 'A' || r > 'Z' {
			allASCIIUpper = false
			break
		}
	}
	if allASCIIUpper {
		if _, ok := syntheticTags[name]; ok {
			return Tag{name: name, synthetic: true}, nil
		}
		return Tag{}, fmt.Errorf("%w: %q", ErrInvalidTag, name)
	}

	for i, r := range name {
		if i == 0 {
			if unicode.IsSpace(r) || (r >= '0' && r <= '9') || strings.ContainsRune(invalidTagFirstChars, r) {
				return Tag{}, fmt.Errorf("%w: %q", ErrInvalidTag, name)
			}
		} else if unicode.IsSpace(r) || r == ':' {
			return Tag{}, fmt.Errorf("%w: %q", ErrInvalidTag, name)
		}
	}
	return Tag{name: name, synthetic: false}, nil
}

// String returns the tag text.
func (t Tag) String() string {
	return t.name
}

// IsSynthetic reports whether the tag is a computed synthetic tag.
func (t Tag) IsSynthetic() bool {
	return t.synthetic
}

// IsUser reports whether the tag is a user-defined tag.
func (t Tag) IsUser() bool {
	return !t.synthetic && t.name != ""
}

// Annotation represents a timestamped note attached to a task.
type Annotation struct {
	Entry       time.Time
	Description string
}

// VersionInfo reports ABI, FFI shim, and upstream TaskChampion version info.
type VersionInfo struct {
	ABIVersion          uint32
	FFIVersion          string
	TaskChampionVersion string
	Features            []string
}

// NewUUID generates a random canonical lowercase hyphenated UUIDv4 string.
func NewUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("taskchampion: crypto/rand failed: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ValidateUUID verifies that s is a canonical lowercase hyphenated UUID string
// (8-4-4-4-12 lowercase hex digits).
func ValidateUUID(s string) error {
	if len(s) != 36 {
		return fmt.Errorf("%w: %q", ErrInvalidUUID, s)
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return fmt.Errorf("%w: %q", ErrInvalidUUID, s)
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return fmt.Errorf("%w: %q", ErrInvalidUUID, s)
			}
		}
	}
	return nil
}
