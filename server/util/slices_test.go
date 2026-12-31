package util

import (
	"reflect"
	"testing"
)

func TestMap(t *testing.T) {
	empty := Map([]int{}, func(v int) int { return v * 2 })
	if empty == nil || len(empty) != 0 {
		t.Fatalf("Map on empty slice should return non-nil empty slice, got %#v", empty)
	}

	got := Map([]int{1, 2, 3}, func(v int) string {
		if v == 1 {
			return "one"
		}
		if v == 2 {
			return "two"
		}
		return "three"
	})
	want := []string{"one", "two", "three"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Map() = %#v, want %#v", got, want)
	}
}

func TestAnyAll(t *testing.T) {
	if Any([]bool{}) {
		t.Fatal("Any(empty) should be false")
	}
	if !All([]bool{}) {
		t.Fatal("All(empty) should be true")
	}
	if !Any([]bool{false, true, false}) {
		t.Fatal("Any should find true")
	}
	if Any([]bool{false, false}) {
		t.Fatal("Any should be false when all false")
	}
	if !All([]bool{true, true}) {
		t.Fatal("All should be true when all true")
	}
	if All([]bool{true, false}) {
		t.Fatal("All should be false when one false")
	}
}

func TestIndexFuncContainsFunc(t *testing.T) {
	arr := []int{1, 2, 3, 4}
	isEven := func(v int) bool { return v%2 == 0 }

	if got := IndexFunc(arr, isEven); got != 1 {
		t.Fatalf("IndexFunc() = %d, want 1", got)
	}
	if got := IndexFunc(arr, func(v int) bool { return v > 10 }); got != -1 {
		t.Fatalf("IndexFunc() not found = %d, want -1", got)
	}
	if !ContainsFunc(arr, isEven) {
		t.Fatal("ContainsFunc should be true")
	}
	if ContainsFunc(arr, func(v int) bool { return v > 10 }) {
		t.Fatal("ContainsFunc should be false")
	}
	if IndexFunc([]int(nil), isEven) != -1 {
		t.Fatal("IndexFunc(nil) should be -1")
	}
}

func TestIntToString(t *testing.T) {
	if got, want := IntToString([]int{-1, 0, 5}), []string{"-1", "0", "5"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("IntToString([]int) = %#v, want %#v", got, want)
	}
	if got, want := IntToString([]int64{-1234567890, 42, 0}), []string{"-1234567890", "42", "0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("IntToString([]int64) = %#v, want %#v", got, want)
	}
}

func TestSetDiff(t *testing.T) {
	got := SetDiff([]int{1, 2, 2, 3}, []int{3})
	want := []int{1, 2, 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SetDiff() = %#v, want %#v", got, want)
	}

	if got := SetDiff([]int{1, 2}, []int{1, 2, 3}); got != nil {
		t.Fatalf("SetDiff with no difference should be nil, got %#v", got)
	}
}

func TestSortMapByValue(t *testing.T) {
	if got := SortMapByValue(map[int64]int64{}, true); got != nil {
		t.Fatalf("SortMapByValue(empty) should be nil, got %#v", got)
	}

	m := map[int64]int64{10: 3, 20: 1, 30: 2, 40: 2}
	for _, desc := range []bool{true, false} {
		keys := SortMapByValue(m, desc)
		if len(keys) != len(m) {
			t.Fatalf("desc=%v: got %d keys, want %d", desc, len(keys), len(m))
		}
		seen := make(map[int64]bool, len(keys))
		var prev int64
		for i, k := range keys {
			if seen[k] {
				t.Fatalf("desc=%v: duplicate key %d", desc, k)
			}
			seen[k] = true
			val := m[k]
			if i > 0 {
				if desc && prev < val {
					t.Fatalf("desc=true: values not descending at index %d: %d then %d", i, prev, val)
				}
				if !desc && prev > val {
					t.Fatalf("desc=false: values not ascending at index %d: %d then %d", i, prev, val)
				}
			}
			prev = val
		}
	}
}
