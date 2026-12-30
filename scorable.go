// Copyright 2011 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

package skiplist

import "reflect"

// Scorable is implemented by keys that can provide their own ordering score.
//
// If a key implements Scorable, the package-level CalcScore function calls
// Score() instead of deriving a score from the key's value. Score plays the
// same role as Comparable.CalcScore: it is a monotonic hint for navigation,
// not a replacement for Comparable.Compare. See Comparable for the exact
// contract.
type Scorable interface {
	Score() float64
}

// CalcScore computes a float64 navigation score for key.
//
// If key implements Scorable, its Score() method is used. Otherwise CalcScore
// derives a score from the key's value: numeric keys use their numeric value,
// while strings and byte slices use a hash of their first 8 bytes interpreted
// as a big-endian uint64.
//
// Scores are only hints. They let a skip list skip over elements with
// different scores, but keys with equal scores are still ordered and matched
// by the list's Comparable. Custom comparison functions such as
// GreaterThanFunc do not use CalcScore and always return 0.
func CalcScore(key interface{}) (score float64) {
	if scorable, ok := key.(Scorable); ok {
		score = scorable.Score()
		return
	}

	val := reflect.ValueOf(key)
	score = calcScore(val)
	return
}
