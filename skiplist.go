// Copyright 2011 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

// Package skiplist implements an ordered map backed by a skip list.
// See https://en.wikipedia.org/wiki/Skip_list for details on the data
// structure. Search, insertion, and removal take O(log N) time in expectation.
//
// A skip list is created with a Comparable that defines the order and identity
// of its keys. Built-in key types such as Int, Float64, and String are
// strict-typed: a list created with one of them expects keys of that single
// type, and passing a key of another type panics. As a convenience for Go's
// untyped numeric constants, number-like lists also accept int and float64
// keys; this is intended for writing literals such as list.Set(123, "foo")
// in a Float64 list, not for mixing distinct key types. To store arbitrary
// types or more than one key type in the same list, supply a custom Comparable
// (see GreaterThanFunc, LessThanFunc, and Reverse).
//
// To speed up traversal, Comparable also provides a float64 score hint. The
// score must be monotonic with Compare, but Compare always decides key
// identity and final order when scores tie or are NaN. See Comparable and
// CalcScore for the exact contract.
//
// A SkipList is not safe for concurrent use; callers must synchronize
// concurrent reads and writes. Elements removed from a list or left behind
// by Init become stale: their navigation methods return nil or 0 and
// RemoveElement ignores them.
//
// Example:
//
//	// Create a list with int keys.
//	list := skiplist.New(skiplist.Int)
//
//	// Insert values. Value types are not restricted.
//	list.Set(20, "Hello")
//	list.Set(10, "World")
//	list.Set(40, true) // Value type is not restricted.
//	list.Set(40, 1000) // Replace the value of an existing element.
//
//	// Look up elements.
//	e := list.Get(10)          // Returns the element with key 10.
//	_ = e.Value.(string)
//	_, ok := list.GetValue(20) // ok is false if the key is not found.
//	_ = list.MustGetValue(10)  // Returns "World", or panics if not found.
//	_ = list.Get(15)           // Returns nil if not found.
//
//	// Remove an element by key; returns the removed element.
//	_ = list.Remove(40)
//	_ = list.Remove(-20) // Returns nil if not found.
//
//	// Reset the list, invalidating all previously obtained elements.
//	list.Init()
package skiplist

import (
	"fmt"
	"math"
	"math/rand"
	"sync/atomic"
	"time"
)

// DefaultMaxLevel is the initial maximum tower height for newly created
// skip lists. Each new element gets a random level between 1 and the
// list's current maximum, with the probability of each extra level being 1/2.
//
// Changing DefaultMaxLevel affects only lists created afterwards. Existing
// lists can be resized with SetMaxLevel.
var DefaultMaxLevel = 48

// preallocDefaultMaxLevel is a constant to alloc memory on stack when Set new element.
const preallocDefaultMaxLevel = 48

// SkipList is the header of a skip list.
type SkipList struct {
	elementHeader

	comparable Comparable
	rand       *rand.Rand

	maxLevel int
	length   int
	back     *Element

	// generation is accessed atomically. Elements hold a snapshot of its value.
	generation uint32
}

// New creates a new skip list whose keys are ordered by comparable.
//
// comparable must not be nil. Built-in key types such as Int, Float64, and
// String are strict-typed: use them when every key in the list has that
// single type. Number-like built-in types additionally accept int and
// float64 keys as a convenience for Go's untyped numeric constants; this
// does not make them mixed-type lists. For arbitrary types or a mix of key
// types, implement Comparable yourself, or use GreaterThanFunc,
// LessThanFunc, or Reverse.
//
// The returned list is not safe for concurrent use.
func New(comparable Comparable) *SkipList {
	if DefaultMaxLevel <= 0 {
		panic("skiplist default level must not be zero or negative")
	}

	source := rand.NewSource(time.Now().UnixNano())
	return &SkipList{
		elementHeader: elementHeader{
			levels: make([]*Element, DefaultMaxLevel),
		},

		comparable: comparable,
		rand:       rand.New(source),

		maxLevel: DefaultMaxLevel,
	}
}

// Init removes all elements from the list while keeping its comparable,
// random source, and maximum level. It returns list.
//
// All elements previously obtained from list become stale: their navigation
// methods return nil or 0 and RemoveElement ignores them.
func (list *SkipList) Init() *SkipList {
	list.back = nil
	list.length = 0
	list.levels = make([]*Element, len(list.levels))
	atomic.AddUint32(&list.generation, 1)
	return list
}

// SetRandSource replaces the random source used to choose element levels.
//
// By default each list uses its own math/rand source seeded with the current
// time, so no global mutex is involved. Call SetRandSource before the list
// is accessed concurrently or before inserting elements; changing the
// source while the list is in use is not safe.
func (list *SkipList) SetRandSource(source rand.Source) {
	list.rand = rand.New(source)
}

// Front returns the first element, or nil if the list is empty.
//
// The complexity is O(1).
func (list *SkipList) Front() *Element {
	return list.levels[0]
}

// Back returns the last element, or nil if the list is empty.
//
// The complexity is O(1).
func (list *SkipList) Back() *Element {
	return list.back
}

// Len returns the number of elements in the list.
//
// The complexity is O(1).
func (list *SkipList) Len() int {
	return list.length
}

// Set associates value with key and returns the element holding them.
// If an equal key already exists (Compare returns 0), its value is replaced
// in place and the existing element is returned; the stored key is unchanged.
// Built-in key types panic if key does not match the list's key type,
// except for the numeric constant convenience documented in New.
//
// The expected complexity is O(log N).
func (list *SkipList) Set(key, value interface{}) (elem *Element) {
	score := list.calcScore(key)

	// Happy path for empty list.
	if list.length == 0 {
		level := list.randLevel()
		elem = newElement(list, level, score, key, value)

		for i := 0; i < level; i++ {
			list.levels[i] = elem
		}

		list.back = elem
		list.length++
		return
	}

	// Find out previous elements on every possible levels.
	max := len(list.levels)
	prevHeader := &list.elementHeader

	var maxStaticAllocElemHeaders [preallocDefaultMaxLevel]*elementHeader
	var prevElemHeaders []*elementHeader

	if max <= preallocDefaultMaxLevel {
		prevElemHeaders = maxStaticAllocElemHeaders[:max]
	} else {
		prevElemHeaders = make([]*elementHeader, max)
	}

	for i := max - 1; i >= 0; {
		prevElemHeaders[i] = prevHeader

		for next := prevHeader.levels[i]; next != nil; next = prevHeader.levels[i] {
			if comp := list.compare(score, key, next); comp <= 0 {
				// Find the elem with the same key.
				// Update value and return the elem.
				if comp == 0 {
					elem = next
					elem.Value = value
					return
				}

				break
			}

			prevHeader = &next.elementHeader
			prevElemHeaders[i] = prevHeader
		}

		// Skip levels if they point to the same element as topLevel.
		topLevel := prevHeader.levels[i]

		for i--; i >= 0 && prevHeader.levels[i] == topLevel; i-- {
			prevElemHeaders[i] = prevHeader
		}
	}

	// Create a new element.
	level := list.randLevel()
	elem = newElement(list, level, score, key, value)

	// Set up prev element.
	if prev := prevElemHeaders[0]; prev != &list.elementHeader {
		elem.prev = prev.Element()
	}

	// Set up prevTopLevel.
	if prev := prevElemHeaders[level-1]; prev != &list.elementHeader {
		elem.prevTopLevel = prev.Element()
	}

	// Set up levels.
	for i := 0; i < level; i++ {
		elem.levels[i] = prevElemHeaders[i].levels[i]
		prevElemHeaders[i].levels[i] = elem
	}

	// Find out the largest level with next element.
	largestLevel := 0

	for i := level - 1; i >= 0; i-- {
		if elem.levels[i] != nil {
			largestLevel = i + 1
			break
		}
	}

	// Adjust prev and prevTopLevel of next elements.
	if next := elem.levels[0]; next != nil {
		next.prev = elem
	}

	for i := 0; i < largestLevel; {
		next := elem.levels[i]
		nextLevel := next.Level()

		if nextLevel <= level {
			next.prevTopLevel = elem
		}

		i = nextLevel
	}

	// If the elem is the last element, set it as back.
	if elem.Next() == nil {
		list.back = elem
	}

	list.length++
	return
}

func (list *SkipList) findNext(start *Element, score float64, key interface{}) (elem *Element) {
	// A removed element, an element left behind by Init, or an element
	// from another list has no position in this list. Like the stale
	// navigation methods on Element, report no element instead of
	// returning the stale element itself or walking its old links.
	if start != nil && (start.list != list || !start.valid()) {
		return
	}

	if list.length == 0 {
		return
	}

	if start == nil && list.compare(score, key, list.Front()) <= 0 {
		elem = list.Front()
		return
	}
	if start != nil && list.compare(score, key, start) <= 0 {
		elem = start
		return
	}
	if list.compare(score, key, list.Back()) > 0 {
		return
	}

	var prevHeader *elementHeader
	if start == nil {
		prevHeader = &list.elementHeader
	} else {
		prevHeader = &start.elementHeader
	}
	i := len(prevHeader.levels) - 1

	// Find out previous elements on every possible levels.
	for i >= 0 {
		for next := prevHeader.levels[i]; next != nil; next = prevHeader.levels[i] {
			if comp := list.compare(score, key, next); comp <= 0 {
				elem = next
				if comp == 0 {
					return
				}

				break
			}

			prevHeader = &next.elementHeader
		}

		topLevel := prevHeader.levels[i]

		// Skip levels if they point to the same element as topLevel.
		for i--; i >= 0 && prevHeader.levels[i] == topLevel; i-- {
		}
	}

	return
}

// FindNext returns the first element at or after start whose key is greater
// than or equal to key, or nil if no such element exists.
//
// If start is nil, the search begins at the front of the list. If start's key
// is already greater than or equal to key, start is returned. If start was
// removed, left behind by Init, or belongs to another list, FindNext returns
// nil.
//
// The expected complexity is O(log N).
func (list *SkipList) FindNext(start *Element, key interface{}) (elem *Element) {
	return list.findNext(start, list.calcScore(key), key)
}

// Find returns the first element whose key is greater than or equal to key,
// or nil if there is no such element. It is shorthand for FindNext(nil, key).
//
// The expected complexity is O(log N).
func (list *SkipList) Find(key interface{}) (elem *Element) {
	return list.FindNext(nil, key)
}

// Get returns the element whose key is equal to key, or nil if it is not
// found. Equality is defined by Comparable.Compare returning 0.
//
// The expected complexity is O(log N).
func (list *SkipList) Get(key interface{}) (elem *Element) {
	score := list.calcScore(key)

	firstElem := list.findNext(nil, score, key)
	if firstElem == nil {
		return
	}

	if list.compare(score, key, firstElem) != 0 {
		return
	}

	elem = firstElem
	return
}

// GetValue returns the value associated with key and reports whether key was
// found. It is shorthand for checking Get(key) and reading its Value.
//
// The expected complexity is O(log N).
func (list *SkipList) GetValue(key interface{}) (val interface{}, ok bool) {
	element := list.Get(key)

	if element == nil {
		return
	}

	val = element.Value
	ok = true
	return
}

// MustGetValue returns the value associated with key, or panics if key is
// not in the list.
//
// The expected complexity is O(log N).
func (list *SkipList) MustGetValue(key interface{}) interface{} {
	element := list.Get(key)

	if element == nil {
		panic(fmt.Errorf("skiplist: cannot find key `%v` in skiplist", key))
	}

	return element.Value
}

// Remove removes the element with the given key and returns it, or nil if
// no equal key exists. The returned element is stale and its navigation
// methods return nil or 0.
//
// The expected complexity is O(log N).
func (list *SkipList) Remove(key interface{}) (elem *Element) {
	elem = list.Get(key)

	if elem == nil {
		return
	}

	list.RemoveElement(elem)
	return
}

// RemoveFront removes and returns the first element, or nil if the list is
// empty. The returned element is stale.
//
// The expected complexity is O(log N).
func (list *SkipList) RemoveFront() (front *Element) {
	if list.length == 0 {
		return
	}

	front = list.Front()
	list.RemoveElement(front)
	return
}

// RemoveBack removes and returns the last element, or nil if the list is
// empty. The returned element is stale.
//
// The expected complexity is O(log N).
func (list *SkipList) RemoveBack() (back *Element) {
	if list.length == 0 {
		return
	}

	back = list.back
	list.RemoveElement(back)
	return
}

// RemoveElement removes elem from the list. It does nothing if elem is nil,
// stale, or belongs to a different list. After removal, elem is stale.
//
// The expected complexity is O(log N).
func (list *SkipList) RemoveElement(elem *Element) {
	if elem == nil || elem.list != list || !elem.valid() {
		return
	}

	level := elem.Level()

	// Find out all previous elements.
	max := 0
	prevElems := make([]*Element, level)
	prev := elem.prev

	for prev != nil && max < level {
		prevLevel := len(prev.levels)

		for ; max < prevLevel && max < level; max++ {
			prevElems[max] = prev
		}

		for prev = prev.prevTopLevel; prev != nil && prev.Level() == prevLevel; prev = prev.prevTopLevel {
		}
	}

	// Adjust prev elements which point to elem directly.
	for i := 0; i < max; i++ {
		prevElems[i].levels[i] = elem.levels[i]
	}

	for i := max; i < level; i++ {
		list.levels[i] = elem.levels[i]
	}

	// Adjust prev and prevTopLevel of next elements.
	if next := elem.Next(); next != nil {
		next.prev = elem.prev
	}

	for i := 0; i < level; {
		next := elem.levels[i]

		if next == nil || next.prevTopLevel != elem {
			break
		}

		i = next.Level()
		next.prevTopLevel = prevElems[i-1]
	}

	// Adjust list.Back() if necessary.
	if list.back == elem {
		list.back = elem.prev
	}

	list.length--
	elem.reset()
}

// MaxLevel returns the maximum tower height used when generating random
// levels for new elements. The actual number of levels in the list may be
// larger if an existing element is taller.
func (list *SkipList) MaxLevel() int {
	return list.maxLevel
}

// SetMaxLevel changes the maximum tower height used for new elements and
// returns the previous number of levels in the list.
//
// Lowering the limit never truncates levels that are still needed by
// existing elements. It panics if level is not greater than 0.
func (list *SkipList) SetMaxLevel(level int) (old int) {
	if level <= 0 {
		panic(fmt.Errorf("skiplist: level must be larger than 0 (current is %v)", level))
	}

	list.maxLevel = level
	old = len(list.levels)

	if level == old {
		return
	}

	if old > level {
		for i := old - 1; i >= level; i-- {
			if list.levels[i] != nil {
				level = i + 1
				break
			}
		}

		list.levels = list.levels[:level]
		return
	}

	if level <= cap(list.levels) {
		list.levels = list.levels[:level]
		return
	}

	levels := make([]*Element, level)
	copy(levels, list.levels)
	list.levels = levels
	return
}

func (list *SkipList) randLevel() int {
	estimated := list.maxLevel
	const prob = 1 << 30 // Half of 2^31.
	rand := list.rand
	i := 1

	for ; i < estimated; i++ {
		if rand.Int31() < prob {
			break
		}
	}

	return i
}

// compare compares value of two elements and returns -1, 0 and 1.
func (list *SkipList) compare(score float64, key interface{}, rhs *Element) int {
	// A NaN score is neither greater nor smaller than any other score,
	// so it cannot decide the order. Let the comparable compare the keys.
	if math.IsNaN(score) || math.IsNaN(rhs.score) {
		return list.comparable.Compare(key, rhs.key)
	}

	if score != rhs.score {
		if score > rhs.score {
			return 1
		} else if score < rhs.score {
			return -1
		}

		return 0
	}

	return list.comparable.Compare(key, rhs.key)
}

func (list *SkipList) calcScore(key interface{}) (score float64) {
	score = list.comparable.CalcScore(key)
	return
}
