package model

import "testing"

func TestPriorityLevels(t *testing.T) {
	for level, p := range map[int]Priority{1: PriorityLow, 2: PriorityMedium, 3: PriorityHigh} {
		if p.Level() != level {
			t.Errorf("%s.Level() = %d, want %d", p, p.Level(), level)
		}
		if got, ok := PriorityFromLevel(level); !ok || got != p {
			t.Errorf("PriorityFromLevel(%d) = %q, %v", level, got, ok)
		}
	}
	if Priority("urgent").Level() != 0 {
		t.Error("an unknown priority has a level")
	}
	for _, level := range []int{0, 4} {
		if _, ok := PriorityFromLevel(level); ok {
			t.Errorf("PriorityFromLevel(%d) is known", level)
		}
	}
}

func TestNullablePtr(t *testing.T) {
	for _, n := range []Nullable[string]{{}, {Set: true, Null: true}, {Value: "not sent"}} {
		if got := n.Ptr(); got != nil {
			t.Errorf("%+v: Ptr() = %q", n, *got)
		}
	}
	for _, value := range []string{"", "abc"} {
		if got := (Nullable[string]{Set: true, Value: value}).Ptr(); got == nil || *got != value {
			t.Errorf("%q: Ptr() = %v", value, got)
		}
	}
}
