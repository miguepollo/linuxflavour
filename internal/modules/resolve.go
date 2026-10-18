package modules

import "fmt"

// Order returns mods for ids plus their dependencies, dependencies first.
func Order(catalog map[string]Module, ids []string) ([]Module, error) {
	var ordered []Module
	visiting := map[string]bool{}
	visited := map[string]bool{}
	var walk func(string) error
	walk = func(id string) error {
		if visited[id] {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("dependency cycle at %s", id)
		}
		module, ok := catalog[id]
		if !ok {
			return fmt.Errorf("unknown module %s", id)
		}
		visiting[id] = true
		for _, dep := range module.Depends {
			if err := walk(dep); err != nil {
				return err
			}
		}
		visiting[id] = false
		visited[id] = true
		ordered = append(ordered, module)
		return nil
	}
	for _, id := range ids {
		if err := walk(id); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

// Conflict returns an error when id conflicts with an enabled module.
func Conflict(catalog map[string]Module, enabled []string, id string) error {
	module, ok := catalog[id]
	if !ok {
		return fmt.Errorf("unknown module %s", id)
	}
	enabledSet := map[string]bool{}
	for _, item := range enabled {
		enabledSet[item] = true
	}
	for _, otherID := range enabled {
		if otherID == id {
			continue
		}
		other := catalog[otherID]
		for _, conflict := range other.Conflicts {
			if conflict == id {
				return fmt.Errorf("%s conflicts with enabled module %s", id, otherID)
			}
		}
		for _, conflict := range module.Conflicts {
			if conflict == otherID {
				return fmt.Errorf("%s conflicts with enabled module %s", id, otherID)
			}
		}
	}
	for _, dep := range module.Depends {
		if !enabledSet[dep] && !catalogHas(catalog, dep) {
			return fmt.Errorf("%s depends on unknown module %s", id, dep)
		}
	}
	return nil
}

func catalogHas(catalog map[string]Module, id string) bool {
	_, ok := catalog[id]
	return ok
}
