package queue

import "testing"

func TestPriority(t *testing.T) {
	var q Queue
	q.Push([]byte("low"), 1)
	q.Push([]byte("high"), 5)

	v, ok := q.Pop()
	if !ok || string(v) != "high" {
		t.Fatalf("first Pop() = %q, %v, want \"high\", true", v, ok)
	}
	v, ok = q.Pop()
	if !ok || string(v) != "low" {
		t.Fatalf("second Pop() = %q, %v, want \"low\", true", v, ok)
	}
}
