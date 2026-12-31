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
	s.Add([]byte("a"), 10, 0)
	s.Add([]byte("c"), 20, 0)
	s.Add([]byte("b"), 30, 0)
	s.Add([]byte("d"), 15, 0)

	checkPopDue(t, &s, 9)
	checkPopDue(t, &s, 10, "a")
	checkPopDue(t, &s, 10)
	checkPopDue(t, &s, 21, "d", "c")
	checkPopDue(t, &s, 29)
	checkPopDue(t, &s, 30, "b")

	s.Add([]byte("x"), 10, 0)
	s.Add([]byte("y"), 10, 0)
	s.Add([]byte("z"), 10, 0)
	checkPopDue(t, &s, 10, "x", "y", "z")
}

func TestSchedulePeek(t *testing.T) {
	var s Schedule
	s.Add([]byte("a"), 10, 0)
	s.Add([]byte("c"), 20, 0)
	s.Add([]byte("b"), 30, 0)
	s.Add([]byte("d"), 15, 0)

	checkPeek(t, &s, 1, "a")
	checkPeek(t, &s, 3, "a", "d", "c")
	checkPeek(t, &s, 10, "a", "d", "c", "b")
	checkPeek(t, &s, 0, "a", "d", "c", "b")
	checkLen(t, &s, 4)
}

func entryStrings(es []ScheduleEntry) []string {
	var got []string
	for _, e := range es {
		got = append(got, fmt.Sprintf("%s:%d:%g", e.Value, e.Timestamp, e.Priority))
	}
	return got
}

func TestScheduleEntries(t *testing.T) {
	var s Schedule
	s.Add([]byte("a"), 30, 0)
	s.Add([]byte("b"), 10, 1)
	s.Add([]byte("c"), 20, 0)
	s.Add([]byte("d"), 10, 0)

	got := entryStrings(s.Entries())
	checkStrings(t, "Entries()", got, []string{"b:10:1", "d:10:0", "c:20:0", "a:30:0"})
	checkLen(t, &s, 4)
}

func TestPopDuePriority(t *testing.T) {
	var s Schedule
	s.Add([]byte("a"), 30, 5)
	s.Add([]byte("b"), 10, 10)
	s.Add([]byte("c"), 20, 15)

	got := entryStrings(s.PopDuePriority(20))
	checkStrings(t, "PopDuePriority(20)", got, []string{"b:10:10", "c:20:15"})

	s.Add([]byte("d"), 40, 30)
	s.Add([]byte("e"), 30, 20)
	got = entryStrings(s.PopDuePriority(30))
	checkStrings(t, "PopDuePriority(30)", got, []string{"a:30:5", "e:30:20"})
}
