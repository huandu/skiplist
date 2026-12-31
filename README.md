# Skip List in Golang

[![Go](https://github.com/huandu/skiplist/workflows/Go/badge.svg)](https://github.com/huandu/skiplist/actions)
[![Go Doc](https://godoc.org/github.com/huandu/skiplist?status.svg)](https://pkg.go.dev/github.com/huandu/skiplist)
[![Go Report](https://goreportcard.com/badge/github.com/huandu/skiplist)](https://goreportcard.com/report/github.com/huandu/skiplist)
[![Coverage Status](https://coveralls.io/repos/github/huandu/skiplist/badge.svg?branch=master)](https://coveralls.io/github/huandu/skiplist?branch=master)

`skiplist` implements an ordered map using a [skip list](https://en.wikipedia.org/wiki/Skip_list).
Search, insertion, and removal take O(log N) time in expectation, and elements
can be traversed in sorted order in O(1) per step.

## Highlights

- Predefined strict-typed key types for all built-in comparable types, with
  ascending and descending variants (`Int`, `IntDesc`, `Float64`, `String`,
  `Bytes`, and more).
- Custom `Comparable` implementations, `GreaterThanFunc`, `LessThanFunc`, and
  `Reverse` for arbitrary key types or custom ordering.
- Optional `float64` score hints for fast traversal, with `Scorable` support
  for keys that can compute their own score.
- Stale-element safety: elements obtained before a removal or `Init` no
  longer expose links into the live list.

## Install

```bash
go get github.com/huandu/skiplist
```

## Basic Usage

```go
package main

import (
    "fmt"

    "github.com/huandu/skiplist"
)

func main() {
    // Create a list with int keys.
    list := skiplist.New(skiplist.Int)

    // Add values. Value types are not restricted.
    list.Set(12, "hello world")
    list.Set(34, 56)
    list.Set(78, 90.12)

    // Get an element by key.
    elem := list.Get(34) // Value is stored in elem.Value.
    fmt.Println(elem.Value)

    // Traverse to adjacent elements.
    next := elem.Next()
    prev := next.Prev()
    fmt.Println(next.Value, prev.Value)

    // Or read the value directly, like a map.
    val, ok := list.GetValue(34)
    fmt.Println(val, ok)

    // Find the first element whose key is greater than or equal to 30.
    foundElem := list.Find(30)
    fmt.Println(foundElem.Key(), foundElem.Value)

    // Remove an element by key.
    list.Remove(34)
}
```

Output:

```
56
90.12 56
56 true
34 56
```

## Key Types and Ordering

A list is created with a `Comparable` that defines both the sort order and key
identity: two keys are the same key when `Compare` returns 0.

For convenience, the package provides strict-typed `Comparable` values for
all built-in key types:

| Group | Ascending | Descending |
| --- | --- | --- |
| Byte (`uint8`) | `Byte`, `Uint8` | `ByteDesc`, `Uint8Desc` |
| Rune (`int32`) | `Rune`, `Int32` | `RuneDesc`, `Int32Desc` |
| Signed integers | `Int`, `Int8`, `Int16`, `Int32`, `Int64` | `IntDesc`, `Int8Desc`, `Int16Desc`, `Int32Desc`, `Int64Desc` |
| Unsigned integers | `Uint`, `Uint8`, `Uint16`, `Uint32`, `Uint64`, `Uintptr` | `UintDesc`, `Uint8Desc`, `Uint16Desc`, `Uint32Desc`, `Uint64Desc`, `UintptrDesc` |
| Floats | `Float32`, `Float64` | `Float32Desc`, `Float64Desc` |
| Text and binary | `String`, `Bytes` | `StringDesc`, `BytesDesc` |

Built-in key types are **strict-typed**: a list created with `Uint64` expects
`uint64` keys, and passing a key of another type panics. Integer keys are
compared as integers, so distinct values beyond 2^53 are never conflated by
`float64` rounding. `String` and `Bytes` keys are ordered lexicographically.

There is one deliberate exception for number-like key types. Go's untyped
numeric constants become `int` or `float64` when passed as `interface{}`, so
those two kinds are accepted to let you write literals without conversions:

```go
list := skiplist.New(skiplist.Float64)
list.Set(123, "foo") // untyped constant 123 becomes int
```

This is a convenience for numeric constants, **not** support for mixing
distinct key types: at runtime `interface{}` cannot distinguish a constant
from an explicitly converted value of the same kind. If you need to use
arbitrary types or more than one key type in the same list, provide your own
`Comparable`.

## Custom Comparators

Implement `Comparable` when you need custom key types or custom ordering.

```go
type Comparable interface {
    Compare(lhs, rhs interface{}) int
    CalcScore(key interface{}) float64
}
```

`Compare` returns a negative value when `lhs < rhs`, 0 when the keys are
equal, and a positive value when `lhs > rhs`.

`CalcScore` returns a `float64` hint used to skip over elements quickly. It
must be monotonic with `Compare`: if `Compare(lhs, rhs) < 0`, then
`CalcScore(lhs) <= CalcScore(rhs)`; if `Compare(lhs, rhs) == 0`, then
`CalcScore(lhs) == CalcScore(rhs)`. Whenever two scores are equal or either
score is NaN, `Compare` makes the final decision. Returning a constant such
as 0 is always valid; it simply disables the score fast path.

For simple cases, use `GreaterThanFunc` or `LessThanFunc`. Both take a
function returning a negative value, 0, or a positive value, and return 0
from `CalcScore`. `LessThanFunc` reverses the sign of the comparison
result. `Reverse` reverses any `Comparable` by reversing the sign of `Compare`
and negating `CalcScore`.

```go
type T struct {
    Rad float64
}

list := New(GreaterThanFunc(func(k1, k2 interface{}) int {
    s1 := math.Sin(k1.(T).Rad)
    s2 := math.Sin(k2.(T).Rad)

    if s1 > s2 {
        return 1
    } else if s1 < s2 {
        return -1
    }

    return 0
}))
list.Set(T{math.Pi / 8}, "sin(π/8)")
list.Set(T{math.Pi / 2}, "sin(π/2)")
list.Set(T{math.Pi}, "sin(π)")

fmt.Println(list.Front().Value) // Output: sin(π)
fmt.Println(list.Back().Value)  // Output: sin(π/2)
```

If a key implements `Scorable` (`Score() float64`), the package-level
`CalcScore` function uses that method instead of deriving a score from the
key's value via reflection.

## Stale Elements and Concurrency

Removing an element or calling `Init` invalidates elements previously
obtained from the list. A stale element retains its `Key`, `Score`, and
`Value`, but its navigation methods (`Next`, `Prev`, `NextLevel`,
`PrevLevel`, `Level`) return `nil` or 0 and `RemoveElement` ignores it.
`FindNext` likewise returns `nil` when given a stale element or an element
from another list.

A `SkipList` is **not** safe for concurrent use; callers must synchronize
concurrent reads and writes. `SetRandSource` and `SetMaxLevel` should be
called before the list is shared across goroutines.

## Complexity

| Operation | Expected complexity |
| --- | --- |
| `Front`, `Back`, `Len` | O(1) |
| `Set`, `Get`, `GetValue`, `MustGetValue`, `Find`, `FindNext`, `Remove`, `RemoveElement`, `RemoveFront`, `RemoveBack` | O(log N) |
| `Init` | O(M) to allocate the level slice, where M is the current number of levels |

## License

This library is licensed under the MIT license. See LICENSE for details.
