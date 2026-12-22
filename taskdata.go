package taskchampion

import "time"

// TaskData is the low-level key/value representation of a TaskChampion task.
// Unlike Task, Update does not automatically touch the `modified` property.
type TaskData struct {
	uuid  string
	props map[string]string
}

func newTaskData(uuid string, props map[string]string) *TaskData {
	cp := make(map[string]string, len(props))
	for k, v := range props {
		cp[k] = v
	}
	return &TaskData{
		uuid:  uuid,
		props: cp,
	}
}

// CreateTaskData creates a new empty TaskData snapshot and appends a Create
// operation to ops.
func CreateTaskData(uuid string, ops *Operations) (*TaskData, error) {
	if err := ValidateUUID(uuid); err != nil {
		return nil, err
	}
	if ops != nil {
		ops.Create(uuid)
	}
	return &TaskData{
		uuid:  uuid,
		props: make(map[string]string),
	}, nil
}

// UUID returns this task's canonical UUID string.
func (d *TaskData) UUID() string {
	return d.uuid
}

// Get returns the value of property prop and whether it is present.
func (d *TaskData) Get(prop string) (string, bool) {
	v, ok := d.props[prop]
	return v, ok
}

// Properties returns a defensive copy of the task's raw property map.
func (d *TaskData) Properties() map[string]string {
	out := make(map[string]string, len(d.props))
	for k, v := range d.props {
		out[k] = v
	}
	return out
}

// Clone returns a deep copy of this TaskData snapshot.
func (d *TaskData) Clone() *TaskData {
	return newTaskData(d.uuid, d.props)
}

// Update sets or removes prop on this snapshot and appends an Update operation
// recording the previous value to ops. Passing val == nil removes the property.
func (d *TaskData) Update(prop string, val *string, ops *Operations) {
	var oldVal *string
	if prev, ok := d.props[prop]; ok {
		p := prev
		oldVal = &p
	}
	if val != nil {
		d.props[prop] = *val
	} else {
		delete(d.props, prop)
	}
	if ops != nil {
		ops.updateWithOld(d.uuid, prop, oldVal, val, time.Now().UTC())
	}
}

// Delete clears the task's properties and appends a Delete operation containing
// the previous properties snapshot to ops.
func (d *TaskData) Delete(ops *Operations) {
	old := d.Properties()
	d.props = make(map[string]string)
	if ops != nil {
		ops.Delete(d.uuid, old)
	}
}
