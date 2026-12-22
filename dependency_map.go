package taskchampion

import "slices"

// DependencyMap is an immutable snapshot of pending task dependency
// relationships.
type DependencyMap struct {
	dependencies map[string][]string
	dependents   map[string][]string
}

func newDependencyMap(deps, dependents map[string][]string) *DependencyMap {
	dm := &DependencyMap{
		dependencies: make(map[string][]string, len(deps)),
		dependents:   make(map[string][]string, len(dependents)),
	}
	for k, v := range deps {
		cp := slices.Clone(v)
		dm.dependencies[k] = cp
	}
	for k, v := range dependents {
		cp := slices.Clone(v)
		dm.dependents[k] = cp
	}
	return dm
}

// Dependencies returns the UUIDs of tasks that uuid directly depends on.
// The returned slice is a defensive copy.
func (d *DependencyMap) Dependencies(uuid string) []string {
	if d == nil {
		return nil
	}
	return slices.Clone(d.dependencies[uuid])
}

// Dependents returns the UUIDs of tasks that directly depend on uuid.
// The returned slice is a defensive copy.
func (d *DependencyMap) Dependents(uuid string) []string {
	if d == nil {
		return nil
	}
	return slices.Clone(d.dependents[uuid])
}
