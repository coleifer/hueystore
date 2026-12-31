package store

// Schedule holds values until their timestamps pass. Values come out
// soonest first, and values with equal timestamps come out in the order
// they were added. The zero value is an empty schedule.
type Schedule struct {
	h keyedHeap[int64, []byte]
}

// ScheduleEntry is a scheduled value and timestamp.
type ScheduleEntry struct {
	Value     []byte
	Timestamp int64
}

// Add schedules value at timestamp. The schedule keeps value, so the
// caller must not modify it afterward.
func (s *Schedule) Add(value []byte, timestamp int64) {
	s.h.push(timestamp, value)
}

// Peek returns up to n values, soonest first, without removing them. If
// n <= 0, it returns all of them.
func (s *Schedule) Peek(n int) [][]byte {
	return s.h.entries.peek(n)
}

// Len returns the number of scheduled values.
func (s *Schedule) Len() int {
	return s.h.entries.Len()
}

// PopDue removes and returns every value scheduled at or before now,
// soonest first.
func (s *Schedule) PopDue(now int64) [][]byte {
	var result [][]byte
	for len(s.h.entries) > 0 && s.h.entries[0].key <= now {
		_, v, _ := s.h.pop()
		result = append(result, v)
	}
	return result
}

// Flush removes every value.
func (s *Schedule) Flush() {
	s.h.flush()
}

// Entries returns each value with its timestamp, in order.
func (s *Schedule) Entries() []ScheduleEntry {
	entries := s.h.entries.sortedEntries()
	ses := make([]ScheduleEntry, 0, len(entries))
	for _, e := range entries {
		ses = append(ses, ScheduleEntry{Value: e.value, Timestamp: e.key})
	}
	return ses
}
