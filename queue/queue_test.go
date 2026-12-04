package queue

import (
	"fmt"
	"slices"
	"testing"
)

type sizer interface {
	Len() int
}

type peeker interface {
	Peek(n int) [][]byte
}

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

func checkLen(t *testing.T, s sizer, expected int) {
	t.Helper()
	if l := s.Len(); l != expected {
		t.Fatalf("Len() returned %d, expected %d", l, expected)
	}
}

func checkValues(t *testing.T, label string, got [][]byte, expected []string) {
	t.Helper()
	eq := func(g []byte, w string) bool { return string(g) == w }
	if !slices.EqualFunc(got, expected, eq) {
		t.Fatalf("%s = %q, expected %q", label, got, expected)
	}
}

func checkPeek(t *testing.T, p peeker, n int, expected ...string) {
	t.Helper()
	checkValues(t, fmt.Sprintf("Peek(%d)", n), p.Peek(n), expected)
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

	checkLen(t, &q, 3)
	checkPop(t, &q, "b")
	checkPop(t, &q, "a")
	checkPop(t, &q, "c")
}
