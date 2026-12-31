package store

import (
	"fmt"
	"testing"
)

func appendEvents(e *Events, values ...string) uint64 {
	bs := make([][]byte, len(values))
	for i, v := range values {
		bs[i] = []byte(v)
	}
	return e.Append(bs...)
}

func checkAfter(t *testing.T, e *Events, seq, last uint64, expected ...string) {
	t.Helper()
	gotLast, values := e.After(seq)
	if gotLast != last {
		t.Fatalf("After(%d) last = %d, expected %d", seq, gotLast, last)
	}
	checkValues(t, fmt.Sprintf("After(%d)", seq), values, expected)
}

func TestEventsAppend(t *testing.T) {
	e := NewEvents(5)
	checkLen(t, e, 0)
	checkAfter(t, e, 0, 0)

	assertEqual(t, appendEvents(e, "a", "b"), 2)
	assertEqual(t, appendEvents(e, "c"), 3)
	assertEqual(t, appendEvents(e), 3) // Nothing to add.
	checkLen(t, e, 3)

	checkAfter(t, e, 0, 3, "a", "b", "c")
	checkAfter(t, e, 1, 3, "b", "c")
	checkAfter(t, e, 2, 3, "c")
	checkAfter(t, e, 3, 3)

	// A client holding a number from before a restart.
	checkAfter(t, e, 9, 3)
}

func TestEventsWrap(t *testing.T) {
	e := NewEvents(3)
	for i, v := range []string{"a", "b", "c", "d", "e"} {
		assertEqual(t, appendEvents(e, v), uint64(i+1))
	}
	checkLen(t, e, 3)

	// A client that fell behind gets what is still held.
	checkAfter(t, e, 0, 5, "c", "d", "e")
	checkAfter(t, e, 1, 5, "c", "d", "e")
	checkAfter(t, e, 2, 5, "c", "d", "e")
	checkAfter(t, e, 3, 5, "d", "e")
	checkAfter(t, e, 4, 5, "e")
	checkAfter(t, e, 5, 5)

	assertEqual(t, appendEvents(e, "f", "g"), 7)
	checkAfter(t, e, 0, 7, "e", "f", "g")
	checkAfter(t, e, 5, 7, "f", "g")
}

func TestEventsManyWraps(t *testing.T) {
	// Each value is its own number, around the ring ten times.
	e := NewEvents(3)
	appendEvents(e, "1", "2")
	for n := 3; n <= 30; n++ {
		last := uint64(n)
		assertEqual(t, appendEvents(e, fmt.Sprint(n)), last)
		checkLen(t, e, 3)
		checkAfter(t, e, 0, last,
			fmt.Sprint(n-2), fmt.Sprint(n-1), fmt.Sprint(n))
		checkAfter(t, e, last-1, last, fmt.Sprint(n))
	}
}

func TestEventsAppendPastCapacity(t *testing.T) {
	e := NewEvents(3)
	assertEqual(t, appendEvents(e, "a", "b", "c", "d", "e"), 5)
	checkLen(t, e, 3)
	checkAfter(t, e, 0, 5, "c", "d", "e")
}

func TestEventsFlush(t *testing.T) {
	e := NewEvents(3)
	appendEvents(e, "a", "b")
	e.Flush()
	checkLen(t, e, 0)

	// The numbering carries on, so a client's number stays meaningful.
	checkAfter(t, e, 0, 2)
	assertEqual(t, appendEvents(e, "c"), 3)
	checkLen(t, e, 1)
	checkAfter(t, e, 0, 3, "c")
	checkAfter(t, e, 2, 3, "c")
	checkAfter(t, e, 3, 3)

	appendEvents(e, "d", "e", "f")
	checkAfter(t, e, 0, 6, "d", "e", "f")
}

func TestEventsAfterIsACopy(t *testing.T) {
	e := NewEvents(2)
	appendEvents(e, "a", "b")
	_, got := e.After(0)

	// Overwriting the ring must not change what a caller already has.
	appendEvents(e, "c", "d")
	checkValues(t, "After(0), held by the caller", got, []string{"a", "b"})
}

func TestEventsZeroCapacity(t *testing.T) {
	e := NewEvents(0)
	assertEqual(t, appendEvents(e, "a", "b"), 2)
	checkLen(t, e, 0)
	checkAfter(t, e, 0, 2)
}
