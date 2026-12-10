package store

import (
	"fmt"
	"testing"
)

func TestPriority(t *testing.T) {
	var q Queue
	q.Push([]byte("low"), 1)
	q.Push([]byte("high"), 5)

	checkPop(t, &q, "high")
	checkPop(t, &q, "low")
}

func TestPopPriority(t *testing.T) {
	var q Queue
	q.Push([]byte("low"), 1)
	q.Push([]byte("high"), 5)

	v, p, ok := q.PopWithPriority()
	if !ok || string(v) != "high" || p != 5 {
		t.Fatalf("PopWithPriority() = (%q, %v, %v), expected high, 5, true", v, p, ok)
	}
	v, p, ok = q.PopWithPriority()
	if !ok || string(v) != "low" || p != 1 {
		t.Fatalf("PopWithPriority() = (%q, %v, %v), expected low, 1, true", v, p, ok)
	}
	_, _, ok = q.PopWithPriority()
	if ok {
		t.Fatalf("PopWithPriority() should have been empty.")
	}
}

func TestFIFO(t *testing.T) {
	var q Queue
	q.Push([]byte("a"), 1)
	q.Push([]byte("b"), 1)
	q.Push([]byte("c"), 2)
	q.Push([]byte("d"), 1)
	checkPop(t, &q, "c")
	checkPop(t, &q, "a")
	checkPop(t, &q, "b")
	checkPop(t, &q, "d")
}

func TestPopEmpty(t *testing.T) {
	var q Queue
	checkEmpty(t, &q)
	q.Push([]byte("a"), 1)
	checkPop(t, &q, "a")
	checkEmpty(t, &q)
}

func TestLen(t *testing.T) {
	var q Queue
	checkLen(t, &q, 0)
	for _, v := range []string{"a", "b", "c"} {
		q.Push([]byte(v), 1)
	}
	checkLen(t, &q, 3)
	checkPop(t, &q, "a")
	checkLen(t, &q, 2)
	checkPop(t, &q, "b")
	checkLen(t, &q, 1)
	checkPop(t, &q, "c")
	checkLen(t, &q, 0)
	checkEmpty(t, &q)
}

func TestPeek(t *testing.T) {
	var q Queue
	checkPeek(t, &q, 0)

	q.Push([]byte("a"), 1)
	q.Push([]byte("b"), 2)
	q.Push([]byte("c"), 1)

	checkPeek(t, &q, 0, "b", "a", "c")
	checkPeek(t, &q, 2, "b", "a")
	checkPeek(t, &q, 10, "b", "a", "c")

	checkLen(t, &q, 3)
	checkPop(t, &q, "b")
	checkPop(t, &q, "a")
	checkPop(t, &q, "c")
}

func TestFlush(t *testing.T) {
	var q Queue
	q.Push([]byte("a"), 1)
	q.Push([]byte("b"), 1)
	q.Flush()
	checkLen(t, &q, 0)
}

func TestQueueEntries(t *testing.T) {
	var q Queue
	q.Push([]byte("a"), 1)
	q.Push([]byte("b"), 5)
	q.Push([]byte("c"), 1)
	q.Push([]byte("d"), -2)

	var got []string
	for _, e := range q.Entries() {
		got = append(got, fmt.Sprintf("%s:%g", e.Value, e.Priority))
	}
	checkStrings(t, "Entries()", got, []string{"b:5", "a:1", "c:1", "d:-2"})
	checkLen(t, &q, 4)
}
