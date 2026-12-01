package maptest

import (
	"maps"
	"slices"
	"sort"
)

// Sorted sorts what it collected.
func Sorted(m map[string]int) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// SortedSort uses package sort.
func SortedSort(m map[string]int) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ViaKeys ranges over sorted keys, not the map.
func ViaKeys(m map[string]int) int {
	total := 0
	for _, k := range slices.Sorted(maps.Keys(m)) {
		total = total*31 + m[k]
	}
	return total
}

// Sum is order-independent.
func Sum(m map[string]int) int {
	total := 0
	for _, v := range m {
		total += v
	}
	return total
}

// Invert fills another map: order does not matter.
func Invert(m map[string]int) map[int][]string {
	out := map[int][]string{}
	for k, v := range m {
		out[v] = append(out[v], k)
	}
	return out
}

// Waived says why the order is irrelevant.
func Waived(m map[string]int) []string {
	var keys []string
	//plumblint:ignore maprange the caller treats the result as a set
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
