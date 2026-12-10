package store

import (
	"fmt"
	"testing"
)

func checkPopDue(t *testing.T, s *Schedule, now int64, expected ...string) {
	t.Helper()
	checkValues(t, fmt.Sprintf("PopDue(%d)", now), s.PopDue(now), expected)
}

func TestPopDue(t *testing.T) {
	var s Schedule
	checkPopDue(t, &s, 10)
	s.Add([]byte("a"), 10)
	s.Add([]byte("c"), 20)
	s.Add([]byte("b"), 30)
	s.Add([]byte("d"), 15)

	checkPopDue(t, &s, 9)
	checkPopDue(t, &s, 10, "a")
	checkPopDue(t, &s, 10)
	checkPopDue(t, &s, 21, "d", "c")
	checkPopDue(t, &s, 29)
	checkPopDue(t, &s, 30, "b")

	s.Add([]byte("x"), 10)
	s.Add([]byte("y"), 10)
	s.Add([]byte("z"), 10)
	checkPopDue(t, &s, 10, "x", "y", "z")
}

func TestSchedulePeek(t *testing.T) {
	var s Schedule
	s.Add([]byte("a"), 10)
	s.Add([]byte("c"), 20)
	s.Add([]byte("b"), 30)
	s.Add([]byte("d"), 15)

	checkPeek(t, &s, 1, "a")
	checkPeek(t, &s, 3, "a", "d", "c")
	checkPeek(t, &s, 10, "a", "d", "c", "b")
	checkPeek(t, &s, 0, "a", "d", "c", "b")
	checkLen(t, &s, 4)
}

func TestScheduleEntries(t *testing.T) {
	var s Schedule
	s.Add([]byte("a"), 30)
	s.Add([]byte("b"), 10)
	s.Add([]byte("c"), 20)
	s.Add([]byte("d"), 10)

	var got []string
	for _, e := range s.Entries() {
		got = append(got, fmt.Sprintf("%s:%d", e.Value, e.Timestamp))
	}
	checkStrings(t, "Entries()", got, []string{"b:10", "d:10", "c:20", "a:30"})
	checkLen(t, &s, 4)
}
