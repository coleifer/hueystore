package store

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

func assertEqual[T comparable](t *testing.T, got, expected T) {
	t.Helper()
	if got != expected {
		t.Fatalf("got %v, expected %v", got, expected)
	}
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

func checkStrings(t *testing.T, label string, got, expected []string) {
	t.Helper()
	if !slices.Equal(got, expected) {
		t.Fatalf("%s = %q, want %q", label, got, expected)
	}
}
