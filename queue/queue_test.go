package queue

import (
	"slices"
	"testing"
)

func checkPop(t *testing.T, q *Queue, expected string) {
	t.Helper()
	v, ok := q.Pop()
	if !ok || string(v) != expected {
		t.Fatalf("Pop() = %q, %v, expected %q, true", v, ok, expected)
	}
}

func checkEmpty(t *testing.T, q *Queue) {
	t.Helper()
	v, ok := q.Pop()
	if v != nil || ok {
		t.Fatalf("Pop() returned %q, %v, should be empty", v, ok)
	}
}

func checkLen(t *testing.T, q *Queue, expected int) {
	t.Helper()
	l := q.Len()
	if l != expected {
		t.Fatalf("Len() returned %d, expected %d", l, expected)
	}
}

func checkPeek(t *testing.T, q *Queue, n int, want ...string) {
	t.Helper()
	got := q.Peek(n)
	eq := func(g []byte, w string) bool { return string(g) == w }
	if !slices.EqualFunc(got, want, eq) {
		t.Fatalf("Peek(%d) = %q, want %q", n, got, want)
	}
}

func TestPriority(t *testing.T) {
	var q Queue
	q.Push([]byte("low"), 1)
	q.Push([]byte("high"), 5)

	checkPop(t, &q, "high")
	checkPop(t, &q, "low")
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
}
