// Copyright 2011 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

package skiplist

import (
	"sync/atomic"
	"unsafe"
)

// Element is a node in a skip list. Each element holds a key, its navigation
// score, and an arbitrary value.
//
// Elements can become stale when they are removed or when the list is reset
// with Init. A stale element keeps its Key, Score, and Value, but all
// navigation methods return nil or 0 and RemoveElement ignores it.
type Element struct {
	elementHeader

	// Value holds the value associated with the key. Its type is not restricted.
	Value interface{}
	key   interface{}
	score float64

	prev         *Element  // Points to previous adjacent elem.
	prevTopLevel *Element  // Points to previous element which points to this element's top most level.
	list         *SkipList // The list contains this elem.

	generation uint32
}

// elementHeader is the header of an element or a skip list.
// It must be the first anonymous field in a type to make Element() work correctly.
type elementHeader struct {
	levels []*Element // Next element at all levels.
}

func (header *elementHeader) Element() *Element {
	return (*Element)(unsafe.Pointer(header))
}

func newElement(list *SkipList, level int, score float64, key, value interface{}) *Element {
	return &Element{
		elementHeader: elementHeader{
			levels: make([]*Element, level),
		},
		Value: value,
		key:   key,
		score: score,
		list:  list,

		generation: atomic.LoadUint32(&list.generation),
	}
}

// valid reports whether elem still belongs to the current list generation.
// Elements left behind by Init() or removed from the list are not valid and
// must not expose their stale links.
func (elem *Element) valid() bool {
	return elem.list != nil && elem.generation == atomic.LoadUint32(&elem.list.generation)
}

// Next returns the next adjacent element, or nil if there is none or elem is stale.
func (elem *Element) Next() *Element {
	if !elem.valid() || len(elem.levels) == 0 {
		return nil
	}

	return elem.levels[0]
}

// Prev returns the previous adjacent element, or nil if there is none or elem is stale.
func (elem *Element) Prev() *Element {
	if !elem.valid() {
		return nil
	}

	return elem.prev
}

// NextLevel returns the next element at the given 0-based level, or nil if
// level is out of range or elem is stale.
func (elem *Element) NextLevel(level int) *Element {
	if !elem.valid() || level < 0 || level >= len(elem.levels) {
		return nil
	}

	return elem.levels[level]
}

// PrevLevel returns the previous element that points to elem at the given
// 0-based level, or nil if level is out of range or elem is stale.
func (elem *Element) PrevLevel(level int) *Element {
	if !elem.valid() || level < 0 || level >= len(elem.levels) {
		return nil
	}

	if level == 0 {
		return elem.prev
	}

	if level == len(elem.levels)-1 {
		return elem.prevTopLevel
	}

	prev := elem.prev

	for prev != nil {
		if level < len(prev.levels) {
			return prev
		}

		prev = prev.prevTopLevel
	}

	return prev
}

// Key returns the key stored in elem.
func (elem *Element) Key() interface{} {
	return elem.key
}

// Score returns the navigation score computed for this element's key.
//
// The score is a hint used to speed up traversal; the skip list keeps
// elements in ascending score order, but Compare decides the final order
// whenever scores tie or are NaN. See Comparable for details.
func (elem *Element) Score() float64 {
	return elem.score
}

// Level returns the number of levels (the tower height) of elem.
// It returns 0 if elem is stale.
func (elem *Element) Level() int {
	if !elem.valid() {
		return 0
	}

	return len(elem.levels)
}

func (elem *Element) reset() {
	elem.list = nil
	elem.prev = nil
	elem.prevTopLevel = nil
	elem.levels = nil
}
