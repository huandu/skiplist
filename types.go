// Copyright 2011 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

package skiplist

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
)

// Built-in key types for use with New.
//
// Each key type has an ascending (Asc) and a descending (Desc) variant; Desc
// is the negation of Asc and reverses both the comparison and score order.
// Byte is an alias for Uint8, and Rune is an alias for Int32.
//
//	// Create a list with int keys in ascending order.
//	list := New(Int)
//	// Create a list with float64 keys in descending order.
//	desc := New(Float64Desc)
//
// Built-in key types are strict-typed: a list created with one of them
// expects keys of that single type, and passing a key of another type
// panics. The only exception is for number-like lists, where Go's untyped
// numeric constants become int or float64 when passed as interface{}.
// Those kinds are accepted so that literals work without explicit
// conversions:
//
//	list := New(Float64)
//	list.Set(123, "foo") // untyped constant 123 becomes int
//
// Because interface{} cannot distinguish an untyped constant from an
// explicitly converted value of the same kind, this convenience is not a
// license to mix distinct key types. To store arbitrary types or several
// key types in one list, implement a custom Comparable such as
// GreaterThanFunc.
//
// Integer keys are compared exactly as integers, so distinct values beyond
// 2^53 are never conflated by float64 rounding. String and Bytes keys use a
// hash of their first 8 bytes as a navigation score hint and are ordered
// lexicographically by Compare.
const (
	Byte     = byteType
	ByteAsc  = Byte
	ByteDesc = -Byte

	Rune     = runeType
	RuneAsc  = Rune
	RuneDesc = -Rune

	Int     = intType
	IntAsc  = Int
	IntDesc = -Int

	Int8     = int8Type
	Int8Asc  = Int8
	Int8Desc = -Int8

	Int16     = int16Type
	Int16Asc  = Int16
	Int16Desc = -Int16

	Int32     = int32Type
	Int32Asc  = Int32
	Int32Desc = -Int32

	Int64     = int64Type
	Int64Asc  = Int64
	Int64Desc = -Int64

	Uint     = uintType
	UintAsc  = Uint
	UintDesc = -Uint

	Uint8     = uint8Type
	Uint8Asc  = Uint8
	Uint8Desc = -Uint8

	Uint16     = uint16Type
	Uint16Asc  = Uint16
	Uint16Desc = -Uint16

	Uint32     = uint32Type
	Uint32Asc  = Uint32
	Uint32Desc = -Uint32

	Uint64     = uint64Type
	Uint64Asc  = Uint64
	Uint64Desc = -Uint64

	Uintptr     = uintptrType
	UintptrAsc  = Uintptr
	UintptrDesc = -Uintptr

	Float32     = float32Type
	Float32Asc  = Float32
	Float32Desc = -Float32

	Float64     = float64Type
	Float64Asc  = Float64
	Float64Desc = -Float64

	String     = stringType
	StringAsc  = String
	StringDesc = -String

	Bytes     = bytesType
	BytesAsc  = Bytes
	BytesDesc = -Bytes
)

const (
	byteType    = keyType(reflect.Uint8)
	runeType    = keyType(reflect.Int32)
	intType     = keyType(reflect.Int)
	int8Type    = keyType(reflect.Int8)
	int16Type   = keyType(reflect.Int16)
	int32Type   = keyType(reflect.Int32)
	int64Type   = keyType(reflect.Int64)
	uintType    = keyType(reflect.Uint)
	uint8Type   = keyType(reflect.Uint8)
	uint16Type  = keyType(reflect.Uint16)
	uint32Type  = keyType(reflect.Uint32)
	uint64Type  = keyType(reflect.Uint64)
	uintptrType = keyType(reflect.Uintptr)
	float32Type = keyType(reflect.Float32)
	float64Type = keyType(reflect.Float64)
	stringType  = keyType(reflect.String)
	bytesType   = keyType(reflect.Slice)
)

type keyType int

var _ Comparable = keyType(0)

func (kt keyType) kind() (kind reflect.Kind, reversed bool) {
	if kt < 0 {
		reversed = true
		kt = -kt
	}

	kind = reflect.Kind(kt)
	return
}

func (kt keyType) Compare(lhs, rhs interface{}) int {
	val1 := reflect.ValueOf(lhs)
	val2 := reflect.ValueOf(rhs)
	kind, reversed := kt.kind()
	result := compareTypes(val1, val2, kind)

	if reversed {
		result = -result
	}

	return result
}

var typeOfBytes = reflect.TypeOf([]byte(nil))

func compareTypes(lhs, rhs reflect.Value, kind reflect.Kind) int {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return compareNumbers(lhs, rhs)

	case reflect.String:
		v1 := lhs.String()
		v2 := rhs.String()

		if v1 == v2 {
			return 0
		}

		if v1 > v2 {
			return 1
		}

		return -1

	case reflect.Slice:
		if lhs.Type().ConvertibleTo(typeOfBytes) && rhs.Type().ConvertibleTo(typeOfBytes) {
			bytes1 := lhs.Convert(typeOfBytes).Interface().([]byte)
			bytes2 := rhs.Convert(typeOfBytes).Interface().([]byte)
			return bytes.Compare(bytes1, bytes2)
		}
	}

	panic("never be here")
}

// compareNumbers compares two number-like keys.
//
// Integers are compared as integers, as float64 cannot represent every
// integer beyond 2^53. The kinds of lhs and rhs may differ: in a
// number-like list, a numeric constant arrives as int or float64, and the
// runtime cannot tell it apart from an explicitly converted value of the
// same kind. When an integer and a float have equal scores, the float must
// be integral and is compared against the original integer exactly.
func compareNumbers(lhs, rhs reflect.Value) int {
	lhsInt, lhsUint := isIntKind(lhs.Kind()), isUintKind(lhs.Kind())
	rhsInt, rhsUint := isIntKind(rhs.Kind()), isUintKind(rhs.Kind())

	switch {
	case lhsInt && rhsInt:
		v1 := lhs.Int()
		v2 := rhs.Int()

		if v1 > v2 {
			return 1
		}

		if v1 < v2 {
			return -1
		}

		return 0

	case lhsUint && rhsUint:
		return compareUint64(lhs.Uint(), rhs.Uint())

	case lhsInt && rhsUint:
		if lhs.Int() < 0 {
			return -1
		}

		return compareUint64(uint64(lhs.Int()), rhs.Uint())

	case lhsUint && rhsInt:
		return -compareNumbers(rhs, lhs)
	}

	v1 := calcScore(lhs)
	v2 := calcScore(rhs)
	// NaN is ordered before every non-NaN value and equal to itself,
	// as in sort.Float64s. Without this, every comparison with NaN
	// falls through to 0 and NaN matches any existing key.
	switch {
	case math.IsNaN(v1) && math.IsNaN(v2):
		return 0
	case math.IsNaN(v1):
		return -1
	case math.IsNaN(v2):
		return 1
	}

	if v1 > v2 {
		return 1
	}

	if v1 < v2 {
		return -1
	}

	// Equal scores can hide an integer that rounded to the float key.
	if lhsInt || lhsUint {
		return compareIntegerToScore(lhs, v2)
	}
	if rhsInt || rhsUint {
		return -compareIntegerToScore(rhs, v1)
	}
	return 0
}

// The score of an integer is integral and lies in [-2^63, 2^64].
// The upper endpoint can result from rounding and does not fit in uint64.
func compareIntegerToScore(key reflect.Value, score float64) int {
	if score >= 1<<64 {
		return -1
	}
	if score < 0 {
		return compareNumbers(key, reflect.ValueOf(int64(score)))
	}
	return compareNumbers(key, reflect.ValueOf(uint64(score)))
}

func compareUint64(v1, v2 uint64) int {
	if v1 > v2 {
		return 1
	}

	if v1 < v2 {
		return -1
	}

	return 0
}

func isIntKind(kind reflect.Kind) bool {
	return kind >= reflect.Int && kind <= reflect.Int64
}

func isUintKind(kind reflect.Kind) bool {
	return kind >= reflect.Uint && kind <= reflect.Uintptr
}

var numberLikeKinds = [...]bool{
	reflect.Int:     true,
	reflect.Int8:    true,
	reflect.Int16:   true,
	reflect.Int32:   true,
	reflect.Int64:   true,
	reflect.Uint:    true,
	reflect.Uint8:   true,
	reflect.Uint16:  true,
	reflect.Uint32:  true,
	reflect.Uint64:  true,
	reflect.Uintptr: true,
	reflect.Float32: true,
	reflect.Float64: true,
	reflect.String:  false,
	reflect.Slice:   false,
}

func (kt keyType) CalcScore(key interface{}) float64 {
	k := reflect.ValueOf(key)
	kind, reversed := kt.kind()

	if kk := k.Kind(); kk != kind {
		// Go's untyped numeric constants default to int or float64 when
		// passed as interface{}. Accept those kinds in number-like lists
		// so that literals such as list.Set(123, "foo") work in a
		// Float64 list without an explicit conversion. This is a
		// convenience for constants, not support for mixed key types;
		// interface{} cannot distinguish a constant from a converted value.
		if numberLikeKinds[kind] && (kk == reflect.Int || kk == reflect.Float64) {
			// Allow this key through the type check.
		} else {
			name := kind.String()

			if kind == reflect.Slice {
				name = "[]byte"
			}

			panic(fmt.Errorf("skiplist: key type must be %v, but actual type is %v", name, k.Type()))
		}
	}

	score := calcScore(k)

	if reversed {
		score = -score
	}

	return score
}

func calcScore(val reflect.Value) (score float64) {
	switch val.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		score = float64(val.Int())

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		score = float64(val.Uint())

	case reflect.Float32, reflect.Float64:
		score = val.Float()

	case reflect.String:
		var hash uint64
		str := val.String()
		l := len(str)

		// only use first 8 bytes
		if l > 8 {
			l = 8
		}

		// Consider str as a Big-Endian uint64.
		for i := 0; i < l; i++ {
			shift := uint(64 - 8 - i*8)
			hash |= uint64(str[i]) << shift
		}

		score = float64(hash)

	case reflect.Slice:
		if val.Type().ConvertibleTo(typeOfBytes) {
			var hash uint64
			data := val.Convert(typeOfBytes).Interface().([]byte)

			l := len(data)

			// only use first 8 bytes
			if l > 8 {
				l = 8
			}

			// Consider str as a Big-Endian uint64.
			for i := 0; i < l; i++ {
				shift := uint(64 - 8 - i*8)
				hash |= uint64(data[i]) << shift
			}

			score = float64(hash)
		}
	}

	return
}
