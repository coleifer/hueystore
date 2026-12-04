package queue

import "testing"

func checkPop(t *testing.T, q *Queue, expected string) {
	t.Helper()
	v, ok := q.Pop()
	if !ok || string(v) != expected {
		t.Fatalf("Pop() = %q, %v, , expected \"%s\", true", v, ok, expected)
	}
}

func TestPriority(t *testing.T) {
	var q Queue
	q.Push([]byte("low"), 1)
	q.Push([]byte("high"), 5)

	checkPop(t, &q, "high")
	checkPop(t, &q, "low")
}
