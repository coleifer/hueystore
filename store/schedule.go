package store

// ScheduleEntry is a scheduled value, timestamp and priority.
type ScheduleEntry struct {
	Value     []byte
	Timestamp int64
	Priority  float64
}

// Schedule holds values until their timestamps pass. Values come out
// soonest first, and values with equal timestamps come out in the order
// they were added. The zero value is an empty schedule.
type Schedule struct {
	h keyedHeap[int64, ScheduleEntry]
}

// Add schedules value at timestamp and priority. The schedule keeps value, so
// the caller must not modify it afterward.
func (s *Schedule) Add(value []byte, timestamp int64, priority float64) {
	s.h.push(timestamp, ScheduleEntry{
		Value:     value,
		Timestamp: timestamp,
		Priority:  priority,
	})
}

func entryValues(entries []ScheduleEntry) [][]byte {
	values := make([][]byte, len(entries))
	for i, e := range entries {
		values[i] = e.Value
	}
	return values
}

// Peek returns up to n values, soonest first, without removing them. If
// n <= 0, it returns all of them.
func (s *Schedule) Peek(n int) [][]byte {
	return entryValues(s.h.entries.peek(n))
}

// Len returns the number of scheduled values.
func (s *Schedule) Len() int {
	return s.h.entries.Len()
}

// PopDue removes and returns every value scheduled at or before now,
// soonest first.
func (s *Schedule) PopDue(now int64) [][]byte {
	return entryValues(s.h.popThrough(now))
}

// PopDuePriority removes and returns every ScheduleEntry scheduled at or
// before now, soonest first.
func (s *Schedule) PopDuePriority(now int64) []ScheduleEntry {
	return s.h.popThrough(now)
}

// AnyDue reports whether there are any entries available at or before now.
func (s *Schedule) AnyDue(now int64) bool {
	return s.h.hasReady(now)
}

// Flush removes every value.
func (s *Schedule) Flush() {
	s.h.flush()
}

// Entries returns each value with its timestamp and priority, in order.
func (s *Schedule) Entries() []ScheduleEntry {
	return s.h.entries.peek(0)
}
