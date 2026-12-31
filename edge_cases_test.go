// Copyright 2026 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

package skiplist

import (
	"math"
	"math/rand"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"testing"
)

// TestNumberLikeLargeIntegerKeys exercises all number-like key types with keys
// whose float64 scores collide, and verifies that ordering, lookup and removal
// still use the exact integer values.
func TestNumberLikeLargeIntegerKeys(t *testing.T) {
	if strconv.IntSize != 64 {
		t.Skip("64-bit integer keys require a 64-bit platform")
	}

	base := uint64(1 << 53)
	largeInts := []int64{
		math.MinInt64, -1, 0, 1,
		int64(base) - 1, int64(base), int64(base) + 1, int64(base) + 2,
		math.MaxInt64,
	}
	largeUints := []uint64{
		0, 1, 2,
		base - 1, base, base + 1, base + 2,
		math.MaxUint64,
	}

	cases := []struct {
		name string
		kt   keyType
		keys []interface{}
	}{
		{"IntAsc", Int, []interface{}{
			-1, 0, 1, int(base), int(base) + 1, int(base) + 2,
		}},
		{"IntDesc", IntDesc, []interface{}{
			-1, 0, 1, int(base), int(base) + 1, int(base) + 2,
		}},
		{"Int64Asc", Int64, func() []interface{} {
			keys := make([]interface{}, len(largeInts))
			for i, v := range largeInts {
				keys[i] = v
			}
			return keys
		}()},
		{"Int64Desc", Int64Desc, func() []interface{} {
			keys := make([]interface{}, len(largeInts))
			for i, v := range largeInts {
				keys[i] = v
			}
			return keys
		}()},
		{"UintAsc", Uint, []interface{}{0, 1, uint(base), uint(base) + 1, uint(base) + 2}},
		{"UintDesc", UintDesc, []interface{}{0, 1, uint(base), uint(base) + 1, uint(base) + 2}},
		{"Uint64Asc", Uint64, func() []interface{} {
			keys := make([]interface{}, len(largeUints))
			for i, v := range largeUints {
				keys[i] = v
			}
			return keys
		}()},
		{"Uint64Desc", Uint64Desc, func() []interface{} {
			keys := make([]interface{}, len(largeUints))
			for i, v := range largeUints {
				keys[i] = v
			}
			return keys
		}()},
		{"UintptrAsc", Uintptr, []interface{}{0, 1, uintptr(base), uintptr(base) + 1, uintptr(base) + 2}},
		{"UintptrDesc", UintptrDesc, []interface{}{0, 1, uintptr(base), uintptr(base) + 1, uintptr(base) + 2}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, reverse := range []bool{false, true} {
				list := New(c.kt)
				keys := append([]interface{}(nil), c.keys...)
				if reverse {
					for i, j := 0, len(keys)-1; i < j; i, j = i+1, j-1 {
						keys[i], keys[j] = keys[j], keys[i]
					}
				}

				for i, k := range keys {
					list.Set(k, i)
				}
				if list.Len() != len(keys) {
					t.Fatalf("reverse=%v: Len() = %d, want %d", reverse, list.Len(), len(keys))
				}

				// Walk the list and check strict key order.
				want := append([]interface{}(nil), keys...)
				sort.Slice(want, func(i, j int) bool {
					return c.kt.Compare(want[i], want[j]) < 0
				})
				count := 0
				for e := list.Front(); e != nil; e = e.Next() {
					if count >= len(want) || e.Key() != want[count] {
						t.Fatalf("reverse=%v: element %d = %v, want %v", reverse, count, e.Key(), want[count])
					}
					count++
				}
				if count != len(keys) {
					t.Fatalf("reverse=%v: walked %d elements, want %d", reverse, count, len(keys))
				}

				for i, k := range keys {
					e := list.Get(k)
					if e == nil || e.Value != i {
						t.Fatalf("reverse=%v: Get(%v) = %v, want %d", reverse, k, e, i)
					}
				}

				// Removing and re-inserting large keys must not lose neighbours.
				for i := 0; i < len(keys); i += 2 {
					list.Remove(keys[i])
				}
				for i := 0; i < len(keys); i += 2 {
					if list.Get(keys[i]) != nil {
						t.Fatalf("reverse=%v: removed key %v still present", reverse, keys[i])
					}
					list.Set(keys[i], "again")
				}
				if list.Len() != len(keys) {
					t.Fatalf("reverse=%v: Len() after reinsert = %d, want %d", reverse, list.Len(), len(keys))
				}
			}
		})
	}
}

// TestMixedSignedUnsignedNumberComparison checks comparisons between keys of
// different integer kinds, which happen when a constant key is used in a
// number-like list.
func TestMixedSignedUnsignedNumberComparison(t *testing.T) {
	large := uint64(1 << 53)
	cases := []struct {
		lhs, rhs interface{}
		want     int
	}{
		{int(-1), uint64(0), -1},
		{int(-1), uint64(math.MaxUint64), -1},
		{int64(math.MinInt64), uint64(1), -1},
		{int64(0), uint64(0), 0},
		{int64(1), uint64(1), 0},
		{int64(math.MaxInt64), uint64(math.MaxInt64), 0},
		{int64(math.MaxInt64), uint64(math.MaxInt64) + 1, -1},
		{uint64(0), int(-1), 1},
		{uint64(math.MaxUint64), int(1), 1},
		{large, int64(large + 1), -1},
		{large + 1, int64(large), 1},
		{int64(2), 2.5, -1},
		{2.5, uint64(2), 1},
		{large + 1, float64(large), 1},
		{float64(large + 4), large + 3, 1},
		{-int64(large + 1), -float64(large), -1},
		{int64(math.MinInt64), -float64(1 << 63), 0},
		{int64(math.MaxInt64), float64(1 << 63), -1},
		{uint64(math.MaxUint64), float64(1 << 64), -1},
	}

	for _, c := range cases {
		if got := Int64.Compare(c.lhs, c.rhs); got != c.want {
			t.Errorf("Int64.Compare(%v, %v) = %d, want %d", c.lhs, c.rhs, got, c.want)
		}
		if got := Uint64.Compare(c.lhs, c.rhs); got != c.want {
			t.Errorf("Uint64.Compare(%v, %v) = %d, want %d", c.lhs, c.rhs, got, c.want)
		}
	}
}

func TestMixedIntegerFloatKeys(t *testing.T) {
	const base = uint64(1 << 53)
	for _, kt := range []keyType{Uint64, Uint64Desc} {
		list := New(kt)
		list.Set(base+1, "neighbor")
		list.Set(float64(base), "float")
		if list.Len() != 2 {
			t.Fatalf("kt=%d: Len() = %d for distinct keys with the same score, want 2", kt, list.Len())
		}
		list.Set(base, "updated")
		if list.Len() != 2 || list.MustGetValue(float64(base)) != "updated" {
			t.Fatalf("kt=%d: only the numerically equal key should be updated", kt)
		}
		list.Remove(float64(base))
		if list.Len() != 1 || list.MustGetValue(base+1) != "neighbor" {
			t.Fatalf("kt=%d: removing the float key lost its neighbor", kt)
		}
	}
}

// TestConstantKeysInAllNumberLikeLists verifies that constant int and float64
// keys behave predictably in every number-like list, including mixed large
// integer keys whose float64 scores collide.
func TestConstantKeysInAllNumberLikeLists(t *testing.T) {
	if strconv.IntSize != 64 {
		t.Skip("64-bit integer keys require a 64-bit platform")
	}

	base := uint64(1 << 53)
	keyTypes := []keyType{Int, Int64, Uint, Uint64, Uintptr, Float32, Float64}
	for _, kt := range keyTypes {
		for _, reversed := range []bool{false, true} {
			tkt := kt
			if reversed {
				tkt = -kt
			}
			list := New(tkt)

			list.Set(1, "one")
			list.Set(2.0, "two")
			if got := list.Len(); got != 2 {
				t.Fatalf("kt=%d reversed=%v: Len() = %d, want 2", kt, reversed, got)
			}
			if got := list.Get(1).Value; got != "one" {
				t.Fatalf("kt=%d reversed=%v: constant int key = %v, want one", kt, reversed, got)
			}
			if got := list.Get(2.0).Value; got != "two" {
				t.Fatalf("kt=%d reversed=%v: constant float64 key = %v, want two", kt, reversed, got)
			}

			// Insert large keys alongside constant keys; the score of large
			// keys is identical to float64(base) but exact comparison must
			// still distinguish them.
			for i := uint64(0); i < 8; i++ {
				list.Set(int(base+i), i)
			}
			if got := list.Len(); got != 10 {
				t.Fatalf("kt=%d reversed=%v: Len() = %d, want 10", kt, reversed, got)
			}
			for i := uint64(0); i < 8; i++ {
				if got := list.Get(int(base + i)).Value; got != i {
					t.Fatalf("kt=%d reversed=%v: Get(%d) = %v, want %d", kt, reversed, base+i, got, i)
				}
			}
			list.Remove(1)
			list.Remove(2.0)
			if got := list.Len(); got != 8 {
				t.Fatalf("kt=%d reversed=%v: Len() after removing constants = %d, want 8", kt, reversed, got)
			}
		}
	}
}

// TestConcurrentStaleReadsWithInitAndGC combines the stale-element, max-level
// lowering and large-integer-key regressions under a concurrent GC and reader
// workload, exercising the atomic generation tracking under memory pressure.
func TestConcurrentStaleReadsWithInitAndGC(t *testing.T) {
	list := New(Int64)
	list.SetRandSource(alwaysHighLevelSource{})

	const base = int64(1 << 53)
	stale := list.Set(base, "stale")
	list.Init()

	stop := make(chan struct{})
	var gcWG sync.WaitGroup
	gcWG.Add(1)
	go func() {
		defer gcWG.Done()
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
				_ = make([]byte, 1<<12)
			}
		}
	}()

	var readerWG sync.WaitGroup
	for i := 0; i < 4; i++ {
		readerWG.Add(1)
		go func() {
			defer readerWG.Done()
			for j := 0; j < 5000; j++ {
				stale.Next()
				stale.Prev()
				stale.NextLevel(0)
				stale.PrevLevel(0)
				stale.Level()
				list.RemoveElement(stale)
			}
		}()
	}

	for i := 0; i < 500; i++ {
		list.Init()
		if i%50 == 0 {
			list.SetMaxLevel(1)
		}
	}

	readerWG.Wait()
	close(stop)
	gcWG.Wait()

	if list.Len() != 0 {
		t.Fatalf("Len() = %d, want 0", list.Len())
	}
	if stale.Level() != 0 || stale.Next() != nil || stale.Prev() != nil {
		t.Fatal("stale element still exposes links after concurrent Init and GC")
	}
}

// TestRandomLargeIntegerKeysWithGC checks that random insertions, lookups and
// removals of large integer keys stay consistent across GC cycles.
func TestRandomLargeIntegerKeysWithGC(t *testing.T) {
	if strconv.IntSize != 64 {
		t.Skip("64-bit integer keys require a 64-bit platform")
	}

	const base = int64(1 << 53)
	const n = 256
	r := rand.New(rand.NewSource(42))
	list := New(Int64)
	keys := make([]int64, n)
	for i := range keys {
		keys[i] = base + int64(i) // Adjacent keys share float64 scores.
	}

	for round := 0; round < 20; round++ {
		r.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
		for _, k := range keys {
			list.Set(k, k)
		}
		if round%4 == 0 {
			runtime.GC()
		}
		for i := 0; i < len(keys); i += 2 {
			list.Remove(keys[i])
		}
		if list.Len() != n/2 {
			t.Fatalf("round %d: Len() = %d, want %d", round, list.Len(), n/2)
		}
		for i := 1; i < len(keys); i += 2 {
			e := list.Get(keys[i])
			if e == nil || e.Value != keys[i] {
				t.Fatalf("round %d: Get(%d) failed", round, keys[i])
			}
		}
		for i := 0; i < len(keys); i += 2 {
			if list.Get(keys[i]) != nil {
				t.Fatalf("round %d: removed key %d still present", round, keys[i])
			}
		}
		list.Init()
	}
}

// TestFloatNaNKeys verifies that NaN is a distinct float key ordered before
// every non-NaN key, instead of comparing equal to the first element.
func TestFloatNaNKeys(t *testing.T) {
	for _, c := range []struct {
		lhs, rhs float64
		want     int
	}{
		{math.NaN(), 1, -1}, {1, math.NaN(), 1}, {math.NaN(), math.NaN(), 0},
	} {
		if got := Float64.Compare(c.lhs, c.rhs); got != c.want {
			t.Errorf("Float64.Compare(%v, %v) = %d, want %d", c.lhs, c.rhs, got, c.want)
		}
	}

	list := New(Float64)
	list.Set(2.0, "two")
	list.Set(math.NaN(), "nan")
	list.Set(1.0, "one")
	list.Set(math.Inf(-1), "-inf")
	if list.Len() != 4 || !math.IsNaN(list.Front().Key().(float64)) {
		t.Fatalf("Len() = %d, Front() = %v, want 4 and NaN first", list.Len(), list.Front().Key())
	}
	if got := list.Get(1.0).Value; got != "one" {
		t.Errorf("Get(1) = %v, want one", got)
	}
	list.Set(math.NaN(), "nan-updated")
	if list.Len() != 4 || list.Get(math.NaN()).Value != "nan-updated" {
		t.Errorf("after Set(NaN) Len() = %d, Get(NaN) = %v", list.Len(), list.Get(math.NaN()))
	}
	list.Remove(math.NaN())
	if list.Len() != 3 || list.Get(math.NaN()) != nil {
		t.Errorf("after Remove(NaN) Len() = %d, Get(NaN) = %v", list.Len(), list.Get(math.NaN()))
	}

	desc := New(Float64Desc)
	desc.Set(1.0, "one")
	desc.Set(math.NaN(), "nan")
	desc.Set(2.0, "two")
	if desc.Len() != 3 || !math.IsNaN(desc.Back().Key().(float64)) || desc.Get(math.NaN()).Value != "nan" {
		t.Errorf("desc Len() = %d, Back() = %v, Get(NaN) = %v", desc.Len(), desc.Back().Key(), desc.Get(math.NaN()))
	}
}

// TestFindNextWithStaleOrForeignStart verifies that FindNext does not
// return a removed element, an element left behind by Init, or an element
// from another list as if it were still in this list.
func TestFindNextWithStaleOrForeignStart(t *testing.T) {
	list := New(Int)
	list.Set(10, "ten")
	mid := list.Set(20, "twenty")
	list.Set(30, "thirty")

	if got := list.FindNext(mid, 20); got != mid {
		t.Fatalf("FindNext(mid, 20) = %v, want mid", got)
	}
	list.RemoveElement(mid)
	for _, key := range []int{10, 20, 25} {
		if got := list.FindNext(mid, key); got != nil {
			t.Errorf("FindNext(removed, %d) = key %v, want nil", key, got.Key())
		}
	}

	stale := list.Set(20, "twenty again")
	list.Init()
	list.Set(10, "ten")
	list.Set(30, "thirty")
	for _, key := range []int{10, 20, 25} {
		if got := list.FindNext(stale, key); got != nil {
			t.Errorf("FindNext(stale after Init, %d) = key %v, want nil", key, got.Key())
		}
	}

	other := New(Int)
	foreign := other.Set(20, "foreign")
	other.Set(40, "forty")
	for _, key := range []int{10, 20, 35} {
		if got := list.FindNext(foreign, key); got != nil {
			t.Errorf("FindNext(foreign, %d) = key %v, want nil", key, got.Key())
		}
	}

	// A valid start still works after the guards above.
	if got := list.FindNext(list.Front(), 25); got == nil || got.Key() != 30 {
		t.Errorf("FindNext(Front, 25) = %v, want key 30", got)
	}
}

func TestReverseMinIntComparison(t *testing.T) {
	compare := GreaterThanFunc(func(lhs, rhs interface{}) int {
		switch {
		case lhs.(int) < rhs.(int):
			return -1 << (strconv.IntSize - 1)
		case lhs.(int) > rhs.(int):
			return 1
		}
		return 0
	})

	for name, order := range map[string]Comparable{
		"Reverse":      Reverse(compare),
		"LessThanFunc": LessThanFunc(compare),
	} {
		t.Run(name, func(t *testing.T) {
			list := New(order)
			two := list.Set(2, "two")
			one := list.Set(1, "one")
			if list.Front() != two || list.Back() != one {
				t.Errorf("got keys %v, %v, want 2, 1", list.Front().Key(), list.Back().Key())
			}
			if list.Get(1) != one || list.Get(2) != two {
				t.Error("failed to look up both keys")
			}
		})
	}
}
