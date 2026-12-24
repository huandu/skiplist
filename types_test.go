// Copyright 2011 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

package skiplist

import (
	"testing"

	"github.com/huandu/go-assert"
)

func TestCompareTypes(t *testing.T) {
	a := assert.New(t)
	large := uint64(1 << 53) // It's a variable to compile on 32-bit platforms.
	cases := []struct {
		kt       keyType
		lhs, rhs interface{}
		result   int
	}{
		{Int, 0, 0, 0},
		{Int, 2, 0, 1},
		{Int, -1, 1, -1},
		{Byte, 9, 2, 1},
		{Float32, 1.2, 1.20001, -1},
		{String, "foo", "bar", 1},
		{String, "001", "101", -1},
		{String, "equals", "equals", 0},
		{Bytes, []byte("abcdefghijk"), []byte("abcdefghij"), 1},

		// These neighbors are the same number once they are converted to float64.
		{Int, int(large + 1), int(large), 1},
		{IntDesc, int(large + 1), int(large), -1},
		{Int64, int64(large + 1), int64(large), 1},
		{Uint, uint(large), uint(large + 1), -1},
		{Uint64, large, large + 1, -1},
		{Uintptr, uintptr(large + 1), uintptr(large), 1},

		// A constant key is an int or a float64 in any number-like list.
		{Int64, int64(2), 2.5, -1},
		{Uint64, 2, 2, 0},
		{Uint64, large + 1, int(large), 1},
		{Uint64, -1, uint64(1), -1},
		{Uint64, 2.5, uint64(2), 1},
	}

	for i, c := range cases {
		a.Use(&i, &c)
		a.Equal(c.result, c.kt.Compare(c.lhs, c.rhs))
	}
}

func TestLargeIntegerKeys(t *testing.T) {
	a := assert.New(t)
	list := New(Int)

	large := uint64(1 << 53) // It's a variable to compile on 32-bit platforms.
	base := int(large)

	for i := 0; i < 10; i++ {
		list.Set(base+i, i)
	}

	a.Equal(list.Len(), 10)

	for i := 0; i < 10; i++ {
		a.Equal(list.MustGetValue(base+i), i)
	}
}

func TestConstantKeysInUint64List(t *testing.T) {
	a := assert.New(t)
	list := New(Uint64)

	list.Set(1, "first")
	list.Set(1, "second")
	list.Set(2.0, "float")

	a.Equal(list.Len(), 2)
	a.Equal(list.MustGetValue(uint64(1)), "second")
	a.Equal(list.MustGetValue(2), "float")
}
