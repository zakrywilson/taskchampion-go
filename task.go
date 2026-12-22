package taskchampion

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// knownTaskProps matches upstream taskchampion::task::task::Prop.
var knownTaskProps = map[string]struct{}{
	"description": {},
	"due":         {},
	"modified":    {},
	"start":       {},
	"status":      {},
	"priority":    {},
	"wait":        {},
	"end":         {},
	"entry":       {},
}

func isKnownTaskKey(key string) bool {
	if _, ok := knownTaskProps[key]; ok {
		return true
	}
	return strings.HasPrefix(key, "tag_") ||
		strings.HasPrefix(key, "annotation_") ||
		strings.HasPrefix(key, "dep_") ||
		key == "iter_count"
}

func udaStringToTuple(key string) (namespace, name string) {
	if idx := strings.IndexByte(key, '.'); idx >= 0 {
		return key[:idx], key[idx+1:]
	}
	return "", key
}

func udaTupleToString(namespace, key string) string {
	if namespace == "" {
		return key
	}
	return namespace + "." + key
}

// Task is a lightweight, goroutine-safe snapshot of a TaskChampion task.
// Mutating methods update this snapshot in memory and append the corresponding
// TaskChampion Operation values to the supplied *Operations batch.
type Task struct {
	data            *TaskData
	blocked         bool
	blocking        bool
	updatedModified bool
}

func newTask(data *TaskData, dm *DependencyMap) *Task {
	t := &Task{data: data}
	if dm != nil {
		t.blocked = len(dm.dependencies[data.uuid]) > 0
		t.blocking = len(dm.dependents[data.uuid]) > 0
	}
	return t
}

// CreateTask creates a new empty Task snapshot and appends a Create operation
// to ops. Commit ops via Replica.CommitOperations to persist it.
func CreateTask(uuid string, ops *Operations) (*Task, error) {
	data, err := CreateTaskData(uuid, ops)
	if err != nil {
		return nil, err
	}
	return &Task{data: data}, nil
}

// UUID returns the task's canonical UUID string.
func (t *Task) UUID() string {
	return t.data.UUID()
}

// RawData returns a defensive copy of the underlying TaskData snapshot.
func (t *Task) RawData() *TaskData {
	return t.data.Clone()
}

// Status returns the task status, defaulting to StatusPending if unset.
func (t *Task) Status() Status {
	raw, ok := t.data.Get("status")
	if !ok {
		return StatusPending
	}
	return ParseStatus(raw)
}

// Description returns the task description, or "" if unset.
func (t *Task) Description() string {
	v, _ := t.data.Get("description")
	return v
}

// Priority returns the task priority string, or "" if unset.
func (t *Task) Priority() string {
	v, _ := t.data.Get("priority")
	return v
}

// Entry returns the creation timestamp if set and valid.
func (t *Task) Entry() *time.Time {
	return t.timestampProp("entry")
}

// Modified returns the last modification timestamp if set and valid.
func (t *Task) Modified() *time.Time {
	return t.timestampProp("modified")
}

// Wait returns the wait timestamp if set and valid (even if in the past).
func (t *Task) Wait() *time.Time {
	return t.timestampProp("wait")
}

// Due returns the due timestamp if set and valid.
func (t *Task) Due() *time.Time {
	return t.timestampProp("due")
}

// StartTime returns the start timestamp if set and valid.
func (t *Task) StartTime() *time.Time {
	return t.timestampProp("start")
}

// End returns the end timestamp if set and valid.
func (t *Task) End() *time.Time {
	return t.timestampProp("end")
}

// IsWaiting reports whether the task has a wait timestamp in the future.
func (t *Task) IsWaiting() bool {
	w := t.Wait()
	return w != nil && w.After(time.Now())
}

// IsActive reports whether the task has been started and not stopped.
func (t *Task) IsActive() bool {
	_, ok := t.data.Get("start")
	return ok
}

// IsBlocked reports whether the task has at least one unresolved dependency
// according to the DependencyMap snapshot fetched with the task.
func (t *Task) IsBlocked() bool {
	return t.blocked
}

// IsBlocking reports whether the task has at least one unresolved dependent
// according to the DependencyMap snapshot fetched with the task.
func (t *Task) IsBlocking() bool {
	return t.blocking
}

func (t *Task) hasSyntheticTag(name string) bool {
	switch name {
	case "WAITING":
		return t.IsWaiting()
	case "ACTIVE":
		return t.IsActive()
	case "PENDING":
		return t.Status() == StatusPending
	case "COMPLETED":
		return t.Status() == StatusCompleted
	case "DELETED":
		return t.Status() == StatusDeleted
	case "BLOCKED":
		return t.IsBlocked()
	case "UNBLOCKED":
		return !t.IsBlocked()
	case "BLOCKING":
		return t.IsBlocking()
	default:
		return false
	}
}

// HasTag reports whether the task has the given user or synthetic tag.
func (t *Task) HasTag(tag Tag) bool {
	if tag.IsSynthetic() {
		return t.hasSyntheticTag(tag.name)
	}
	_, ok := t.data.Get("tag_" + tag.name)
	return ok
}

// Tags returns all valid user tags and currently active synthetic tags on the
// task, sorted by tag name.
func (t *Task) Tags() []Tag {
	var tags []Tag
	for _, k := range sortedKeys(t.data.props) {
		if name, ok := strings.CutPrefix(k, "tag_"); ok {
			if tag, err := NewTag(name); err == nil && tag.IsUser() {
				tags = append(tags, tag)
			}
		}
	}
	synthOrder := []string{
		"WAITING", "ACTIVE", "PENDING", "COMPLETED",
		"DELETED", "BLOCKED", "UNBLOCKED", "BLOCKING",
	}
	for _, name := range synthOrder {
		if t.hasSyntheticTag(name) {
			tags = append(tags, Tag{name: name, synthetic: true})
		}
	}
	slices.SortFunc(tags, func(a, b Tag) int {
		return strings.Compare(a.name, b.name)
	})
	return tags
}

// Annotations returns all annotations on the task sorted by entry timestamp.
func (t *Task) Annotations() []Annotation {
	var out []Annotation
	for k, v := range t.data.props {
		rawTS, ok := strings.CutPrefix(k, "annotation_")
		if !ok {
			continue
		}
		secs, err := strconv.ParseInt(rawTS, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, Annotation{
			Entry:       time.Unix(secs, 0).UTC(),
			Description: v,
		})
	}
	slices.SortFunc(out, func(a, b Annotation) int {
		return a.Entry.Compare(b.Entry)
	})
	return out
}

// Dependencies returns the sorted UUIDs of tasks this task depends on.
func (t *Task) Dependencies() []string {
	var deps []string
	for k := range t.data.props {
		rawUUID, ok := strings.CutPrefix(k, "dep_")
		if !ok {
			continue
		}
		if ValidateUUID(rawUUID) == nil {
			deps = append(deps, rawUUID)
		}
	}
	slices.Sort(deps)
	return deps
}

// UDA returns the value of a namespaced user-defined attribute.
func (t *Task) UDA(namespace, key string) (string, bool) {
	return t.LegacyUDA(udaTupleToString(namespace, key))
}

// UDAs returns all user-defined attributes grouped by namespace and key.
// Legacy keys without '.' are placed under namespace "".
func (t *Task) UDAs() map[string]map[string]string {
	out := make(map[string]map[string]string)
	for k, v := range t.data.props {
		if isKnownTaskKey(k) {
			continue
		}
		ns, name := udaStringToTuple(k)
		if out[ns] == nil {
			out[ns] = make(map[string]string)
		}
		out[ns][name] = v
	}
	return out
}

// LegacyUDA returns the value of a flat (non-namespaced) user-defined attribute.
// Returns ("", false) for keys reserved by the TaskChampion data model.
func (t *Task) LegacyUDA(key string) (string, bool) {
	if isKnownTaskKey(key) {
		return "", false
	}
	return t.data.Get(key)
}

// Value returns a raw property value by name.
func (t *Task) Value(key string) (string, bool) {
	return t.data.Get(key)
}

func (t *Task) timestampProp(prop string) *time.Time {
	raw, ok := t.data.Get(prop)
	if !ok {
		return nil
	}
	secs, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil
	}
	ts := time.Unix(secs, 0).UTC()
	return &ts
}

func (t *Task) setTimestamp(prop string, ts *time.Time, ops *Operations) {
	if ts == nil {
		t.SetValue(prop, nil, ops)
		return
	}
	s := strconv.FormatInt(ts.UTC().Unix(), 10)
	t.SetValue(prop, &s, ops)
}

// SetValue sets or removes a property by name, automatically updating the
// `modified` timestamp on the first mutation (unless prop is "modified").
func (t *Task) SetValue(prop string, val *string, ops *Operations) {
	if prop != "modified" && !t.updatedModified {
		now := strconv.FormatInt(time.Now().UTC().Unix(), 10)
		t.data.Update("modified", &now, ops)
	}
	t.updatedModified = true
	t.data.Update(prop, val, ops)
}

// SetStatus sets the task status and updates the `end` property identically to
// upstream taskchampion::Task::set_status.
func (t *Task) SetStatus(status Status, ops *Operations) {
	switch status {
	case StatusPending, StatusRecurring:
		if _, hasEnd := t.data.Get("end"); hasEnd {
			t.setTimestamp("end", nil, ops)
		}
	case StatusCompleted, StatusDeleted:
		if _, hasEnd := t.data.Get("end"); !hasEnd {
			now := time.Now().UTC()
			t.setTimestamp("end", &now, ops)
		}
	}
	s := string(status)
	t.SetValue("status", &s, ops)
}

// SetDescription sets the task description.
func (t *Task) SetDescription(desc string, ops *Operations) {
	t.SetValue("description", &desc, ops)
}

// SetPriority sets the task priority.
func (t *Task) SetPriority(priority string, ops *Operations) {
	t.SetValue("priority", &priority, ops)
}

// SetEntry sets or clears the entry timestamp.
func (t *Task) SetEntry(entry *time.Time, ops *Operations) {
	t.setTimestamp("entry", entry, ops)
}

// SetModified explicitly sets the modified timestamp.
func (t *Task) SetModified(modified time.Time, ops *Operations) {
	t.setTimestamp("modified", &modified, ops)
}

// SetWait sets or clears the wait timestamp.
func (t *Task) SetWait(wait *time.Time, ops *Operations) {
	t.setTimestamp("wait", wait, ops)
}

// SetDue sets or clears the due timestamp.
func (t *Task) SetDue(due *time.Time, ops *Operations) {
	t.setTimestamp("due", due, ops)
}

// Start marks the task as active by setting `start` to the current time if not
// already active.
func (t *Task) Start(ops *Operations) {
	if t.IsActive() {
		return
	}
	now := time.Now().UTC()
	t.setTimestamp("start", &now, ops)
}

// Stop marks the task inactive by removing the `start` property.
func (t *Task) Stop(ops *Operations) {
	t.setTimestamp("start", nil, ops)
}

// Done marks the task completed.
func (t *Task) Done(ops *Operations) {
	t.SetStatus(StatusCompleted, ops)
}

// AddTag adds a user tag to the task. Returns an error for synthetic tags.
func (t *Task) AddTag(tag Tag, ops *Operations) error {
	if tag.IsSynthetic() {
		return fmt.Errorf("%w: synthetic tags cannot be modified", ErrInvalidTag)
	}
	if !tag.IsUser() {
		return fmt.Errorf("%w: empty tag", ErrInvalidTag)
	}
	empty := ""
	t.SetValue("tag_"+tag.name, &empty, ops)
	return nil
}

// RemoveTag removes a user tag from the task. Returns an error for synthetic tags.
func (t *Task) RemoveTag(tag Tag, ops *Operations) error {
	if tag.IsSynthetic() {
		return fmt.Errorf("%w: synthetic tags cannot be modified", ErrInvalidTag)
	}
	if !tag.IsUser() {
		return fmt.Errorf("%w: empty tag", ErrInvalidTag)
	}
	t.SetValue("tag_"+tag.name, nil, ops)
	return nil
}

// AddAnnotation adds or overwrites an annotation at ann.Entry.
func (t *Task) AddAnnotation(ann Annotation, ops *Operations) {
	key := "annotation_" + strconv.FormatInt(ann.Entry.UTC().Unix(), 10)
	desc := ann.Description
	t.SetValue(key, &desc, ops)
}

// RemoveAnnotation removes the annotation with the given entry timestamp.
func (t *Task) RemoveAnnotation(entry time.Time, ops *Operations) {
	key := "annotation_" + strconv.FormatInt(entry.UTC().Unix(), 10)
	t.SetValue(key, nil, ops)
}

// AddDependency adds a dependency on depUUID.
func (t *Task) AddDependency(depUUID string, ops *Operations) error {
	if err := ValidateUUID(depUUID); err != nil {
		return err
	}
	empty := ""
	t.SetValue("dep_"+depUUID, &empty, ops)
	return nil
}

// RemoveDependency removes a dependency on depUUID.
func (t *Task) RemoveDependency(depUUID string, ops *Operations) error {
	if err := ValidateUUID(depUUID); err != nil {
		return err
	}
	t.SetValue("dep_"+depUUID, nil, ops)
	return nil
}

// SetUDA sets a namespaced user-defined attribute.
func (t *Task) SetUDA(namespace, key, val string, ops *Operations) error {
	return t.SetLegacyUDA(udaTupleToString(namespace, key), val, ops)
}

// RemoveUDA removes a namespaced user-defined attribute.
func (t *Task) RemoveUDA(namespace, key string, ops *Operations) error {
	return t.RemoveLegacyUDA(udaTupleToString(namespace, key), ops)
}

// SetLegacyUDA sets a flat user-defined attribute. Returns ErrInvalidArgument
// if key is reserved by the TaskChampion data model.
func (t *Task) SetLegacyUDA(key, val string, ops *Operations) error {
	if isKnownTaskKey(key) {
		return fmt.Errorf("%w: property name %q is reserved and cannot be used as a UDA", ErrInvalidArgument, key)
	}
	t.SetValue(key, &val, ops)
	return nil
}

// RemoveLegacyUDA removes a flat user-defined attribute. Returns
// ErrInvalidArgument if key is reserved by the TaskChampion data model.
func (t *Task) RemoveLegacyUDA(key string, ops *Operations) error {
	if isKnownTaskKey(key) {
		return fmt.Errorf("%w: property name %q is reserved and cannot be used as a UDA", ErrInvalidArgument, key)
	}
	t.SetValue(key, nil, ops)
	return nil
}
