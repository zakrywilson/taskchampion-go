package taskchampion

// WorkingSet is an immutable snapshot mapping short 1-based task indices to
// canonical task UUID strings.
type WorkingSet struct {
	byIndex      map[int]string
	byUUID       map[string]int
	largestIndex int
}

func newWorkingSet(items map[int]string) *WorkingSet {
	ws := &WorkingSet{
		byIndex: make(map[int]string, len(items)),
		byUUID:  make(map[string]int, len(items)),
	}
	for idx, uuid := range items {
		ws.byIndex[idx] = uuid
		ws.byUUID[uuid] = idx
		if idx > ws.largestIndex {
			ws.largestIndex = idx
		}
	}
	return ws
}

// Len returns the number of tasks in the working set.
func (w *WorkingSet) Len() int {
	if w == nil {
		return 0
	}
	return len(w.byIndex)
}

// LargestIndex returns the highest working set index, or 0 if empty.
func (w *WorkingSet) LargestIndex() int {
	if w == nil {
		return 0
	}
	return w.largestIndex
}

// IsEmpty reports whether the working set contains no tasks.
func (w *WorkingSet) IsEmpty() bool {
	return w.Len() == 0
}

// ByIndex looks up the task UUID associated with index.
func (w *WorkingSet) ByIndex(index int) (string, bool) {
	if w == nil {
		return "", false
	}
	uuid, ok := w.byIndex[index]
	return uuid, ok
}

// ByUUID looks up the working set index associated with uuid.
func (w *WorkingSet) ByUUID(uuid string) (int, bool) {
	if w == nil {
		return 0, false
	}
	idx, ok := w.byUUID[uuid]
	return idx, ok
}

// All returns a defensive copy of the index-to-UUID mapping.
func (w *WorkingSet) All() map[int]string {
	if w == nil || len(w.byIndex) == 0 {
		return map[int]string{}
	}
	out := make(map[int]string, len(w.byIndex))
	for idx, uuid := range w.byIndex {
		out[idx] = uuid
	}
	return out
}
