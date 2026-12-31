// Copyright 2011 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

package skiplist

import "strconv"

// Comparable defines how keys are ordered in a skip list.
//
// Compare must return a negative value when lhs is less than rhs, zero when
// the two keys are equal, and a positive value when lhs is greater than rhs.
// It defines both the sort order and key identity: two keys are treated as
// the same key if and only if Compare returns 0.
//
// CalcScore returns a float64 hint that lets the skip list skip over elements
// quickly. It does not decide ordering or equality; whenever two scores are
// equal or either score is NaN, Compare makes the final decision. For the
// hint to be valid, CalcScore must be monotonic with Compare for every pair
// of keys:
//
//	Compare(lhs, rhs) < 0  =>  CalcScore(lhs) <= CalcScore(rhs)
//	Compare(lhs, rhs) == 0 =>  CalcScore(lhs) == CalcScore(rhs)
//	Compare(lhs, rhs) > 0  =>  CalcScore(lhs) >= CalcScore(rhs)
//
// A constant score such as 0 is always valid and simply disables the
// score-based fast path, so Compare is called for every step.
//
// The built-in key types implement Comparable with strict type checking.
// To use custom types, arbitrary types, or a mix of key types in a single
// list, provide your own Comparable implementation.
type Comparable interface {
	Compare(lhs, rhs interface{}) int
	CalcScore(key interface{}) float64
}

var (
	_ Comparable = GreaterThanFunc(nil)
	_ Comparable = LessThanFunc(nil)
)

// GreaterThanFunc adapts a comparison function to Comparable.
//
// f(lhs, rhs) must return a negative value if lhs < rhs, 0 if lhs == rhs,
// and a positive value if lhs > rhs. CalcScore returns 0 for every key,
// so ordering relies entirely on f.
type GreaterThanFunc func(lhs, rhs interface{}) int

// LessThanFunc adapts a comparison function to Comparable in reverse order.
//
// It has the same signature as GreaterThanFunc, but reverses the sign of the result:
// a positive result from f places lhs before rhs. CalcScore returns 0 for
// every key.
type LessThanFunc GreaterThanFunc

// Compare compares lhs and rhs by calling f(lhs, rhs).
func (f GreaterThanFunc) Compare(lhs, rhs interface{}) int {
	return f(lhs, rhs)
}

// CalcScore always returns 0, as there is no way to infer a score from f.
func (f GreaterThanFunc) CalcScore(key interface{}) float64 {
	return 0
}

// Compare reverses the sign of f(lhs, rhs).
func (f LessThanFunc) Compare(lhs, rhs interface{}) int {
	return reverseComparison(f(lhs, rhs))
}

// CalcScore always returns 0, as there is no way to infer a score from f.
func (f LessThanFunc) CalcScore(key interface{}) float64 {
	return 0
}

// Reverse returns a Comparable that reverses the order of comparable.
// It reverses the sign of Compare and negates CalcScore, so a list built with the
// result is ordered from the largest key to the smallest.
func Reverse(comparable Comparable) Comparable {
	return reversedComparable{
		comparable: comparable,
	}
}

type reversedComparable struct {
	comparable Comparable
}

var _ Comparable = reversedComparable{}

func (reversed reversedComparable) Compare(lhs, rhs interface{}) int {
	return reverseComparison(reversed.comparable.Compare(lhs, rhs))
}

func (reversed reversedComparable) CalcScore(key interface{}) float64 {
	return -reversed.comparable.CalcScore(key)
}

func reverseComparison(result int) int {
	// Negating the minimum int would leave it negative.
	const minInt = -1 << (strconv.IntSize - 1)
	if result == minInt {
		return 1
	}
	return -result
}
