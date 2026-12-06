package store

// Queue is a priority queue of opaque values.
type Queue struct {
	h keyedHeap[float64]
}

// Push adds a value to the queue.
func (q *Queue) Push(value []byte, priority float64) {
	q.h.push(-priority, value)
}

func (q *Queue) Pop() ([]byte, bool) {
	return q.h.pop()
}

// Peek returns up to n values in order without removing them.
func (q *Queue) Peek(n int) [][]byte {
	return q.h.entries.peek(n)
}

func (q *Queue) Len() int {
	return q.h.entries.Len()
}

func (q *Queue) Flush() {
	q.h.flush()
}
