package modules

import "testing"

func testCatalog() map[string]Module {
	return map[string]Module{
		"dbus": {ID: "dbus"},
		"audio": {
			ID:      "audio",
			Depends: []string{"dbus"},
		},
		"ssh": {
			ID:        "ssh",
			Conflicts: []string{"audio"},
		},
	}
}

func TestOrderDependenciesFirst(t *testing.T) {
	ordered, err := Order(testCatalog(), []string{"audio"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ordered) != 2 || ordered[0].ID != "dbus" || ordered[1].ID != "audio" {
		t.Fatalf("order = %#v", ordered)
	}
}

func TestOrderCycle(t *testing.T) {
	catalog := map[string]Module{
		"a": {ID: "a", Depends: []string{"b"}},
		"b": {ID: "b", Depends: []string{"a"}},
	}
	if _, err := Order(catalog, []string{"a"}); err == nil {
		t.Fatal("expected a cycle error")
	}
}

func TestConflict(t *testing.T) {
	catalog := testCatalog()
	if err := Conflict(catalog, []string{"audio"}, "ssh"); err == nil {
		t.Fatal("expected a conflict")
	}
	if err := Conflict(catalog, []string{"dbus"}, "audio"); err != nil {
		t.Fatal(err)
	}
}
