package store

type Schedule struct {
	h keyedHeap[int64]
}

func (s *Schedule) Add(value []byte, timestamp int64) {
	s.h.push(timestamp, value)
}

func (s *Schedule) Peek(n int) [][]byte {
	return s.h.entries.peek(n)
}

func (s *Schedule) Len() int {
	return s.h.entries.Len()
}

// PopDue removes and returns every value scheduled at or before now.
func (s *Schedule) PopDue(now int64) [][]byte {
	var result [][]byte
	for len(s.h.entries) > 0 && s.h.entries[0].key <= now {
		v, _ := s.h.pop()
		result = append(result, v)
	}
	return result
}

func (s *Schedule) Flush() {
	s.h.flush()
}
