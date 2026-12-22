package taskchampion

import (
	"slices"
	"time"

	"github.com/zakrywilson/taskchampion-go/internal/ffi"
)

// OperationKind identifies the type of a TaskChampion operation.
type OperationKind string

const (
	OpCreate    OperationKind = "create"
	OpDelete    OperationKind = "delete"
	OpUpdate    OperationKind = "update"
	OpUndoPoint OperationKind = "undo_point"
)

// Operation represents a single change to the TaskChampion task database.
type Operation struct {
	Kind      OperationKind
	UUID      string
	Property  string
	OldValue  *string
	Value     *string
	Timestamp time.Time
	OldTask   map[string]string
}

func cloneStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneStringMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (o Operation) clone() Operation {
	return Operation{
		Kind:      o.Kind,
		UUID:      o.UUID,
		Property:  o.Property,
		OldValue:  cloneStringPtr(o.OldValue),
		Value:     cloneStringPtr(o.Value),
		Timestamp: o.Timestamp,
		OldTask:   cloneStringMap(o.OldTask),
	}
}

func (o Operation) toWire() ffi.WireOperation {
	w := ffi.WireOperation{
		Type: string(o.Kind),
	}
	switch o.Kind {
	case OpCreate:
		w.UUID = o.UUID
	case OpDelete:
		w.UUID = o.UUID
		if o.OldTask != nil {
			w.OldTask = cloneStringMap(o.OldTask)
		} else {
			w.OldTask = map[string]string{}
		}
	case OpUpdate:
		w.UUID = o.UUID
		w.Property = o.Property
		w.OldValue = cloneStringPtr(o.OldValue)
		w.Value = cloneStringPtr(o.Value)
		utc := o.Timestamp.UTC()
		ts := utc.Unix()
		w.Timestamp = &ts
		w.TimestampNanos = uint32(utc.Nanosecond())
	}
	return w
}

func operationFromWire(w ffi.WireOperation) Operation {
	op := Operation{
		Kind:     OperationKind(w.Type),
		UUID:     w.UUID,
		Property: w.Property,
		OldValue: cloneStringPtr(w.OldValue),
		Value:    cloneStringPtr(w.Value),
		OldTask:  cloneStringMap(w.OldTask),
	}
	if w.Timestamp != nil {
		op.Timestamp = time.Unix(*w.Timestamp, int64(w.TimestampNanos)).UTC()
	}
	return op
}

// Operations accumulates an ordered batch of TaskChampion operations to be
// committed atomically via Replica.CommitOperations.
type Operations struct {
	items []Operation
}

// NewOperations returns an empty Operations builder.
func NewOperations() *Operations {
	return &Operations{}
}

// Create appends a Create operation for uuid.
func (o *Operations) Create(uuid string) {
	o.items = append(o.items, Operation{
		Kind: OpCreate,
		UUID: uuid,
	})
}

// Delete appends a Delete operation for uuid with an optional snapshot of the
// task's previous properties (used when undoing the deletion).
func (o *Operations) Delete(uuid string, oldTask map[string]string) {
	o.items = append(o.items, Operation{
		Kind:    OpDelete,
		UUID:    uuid,
		OldTask: cloneStringMap(oldTask),
	})
}

// Update appends an Update operation setting property on uuid to value (nil
// removes the property).
func (o *Operations) Update(uuid, prop string, val *string, ts time.Time) {
	o.items = append(o.items, Operation{
		Kind:      OpUpdate,
		UUID:      uuid,
		Property:  prop,
		Value:     cloneStringPtr(val),
		Timestamp: ts.UTC(),
	})
}

func (o *Operations) updateWithOld(uuid, prop string, oldVal, val *string, ts time.Time) {
	o.items = append(o.items, Operation{
		Kind:      OpUpdate,
		UUID:      uuid,
		Property:  prop,
		OldValue:  cloneStringPtr(oldVal),
		Value:     cloneStringPtr(val),
		Timestamp: ts.UTC(),
	})
}

// UndoPoint appends an UndoPoint marker.
func (o *Operations) UndoPoint() {
	o.items = append(o.items, Operation{
		Kind: OpUndoPoint,
	})
}

// Len returns the number of operations in the batch.
func (o *Operations) Len() int {
	if o == nil {
		return 0
	}
	return len(o.items)
}

// IsEmpty reports whether the batch contains no operations.
func (o *Operations) IsEmpty() bool {
	return o.Len() == 0
}

// Items returns a defensive copy of the operations in order.
func (o *Operations) Items() []Operation {
	if o == nil || len(o.items) == 0 {
		return nil
	}
	out := make([]Operation, len(o.items))
	for i, op := range o.items {
		out[i] = op.clone()
	}
	return out
}

// Clone returns a deep copy of the Operations batch.
func (o *Operations) Clone() *Operations {
	if o == nil {
		return NewOperations()
	}
	return &Operations{items: o.Items()}
}

func (o *Operations) toWireSlice() []ffi.WireOperation {
	if o == nil || len(o.items) == 0 {
		return []ffi.WireOperation{}
	}
	out := make([]ffi.WireOperation, len(o.items))
	for i, op := range o.items {
		out[i] = op.toWire()
	}
	return out
}

func operationsFromWire(items []ffi.WireOperation) *Operations {
	ops := &Operations{
		items: make([]Operation, len(items)),
	}
	for i, w := range items {
		ops.items[i] = operationFromWire(w)
	}
	return ops
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
