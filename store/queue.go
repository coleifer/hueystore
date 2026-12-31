package store

// Queue is a priority queue of opaque values. Higher priorities pop first,
// and equal priorities pop in the order they were pushed. The zero value
// is an empty queue.
type Queue struct {
	h keyedHeap[float64, []byte]
}

// QueueEntry is a queued value and priority.
type QueueEntry struct {
	Value    []byte
	Priority float64
}

// Push adds value to the queue. The queue keeps value, so the caller must
// not modify it afterward.
func (q *Queue) Push(value []byte, priority float64) {
	q.h.push(-priority, value)
}

// Pop removes and returns the next value. It returns false if the queue
// is empty.
func (q *Queue) Pop() ([]byte, bool) {
	v, _, ok := q.PopWithPriority()
	return v, ok
}

// PopWithPriority removes and returns the next value along with its priority.
func (q *Queue) PopWithPriority() ([]byte, float64, bool) {
	priority, v, ok := q.h.pop()
	return v, -priority, ok
}

// Peek returns up to n values in pop order without removing them. If
// n <= 0, it returns all of them.
func (q *Queue) Peek(n int) [][]byte {
	return q.h.entries.peek(n)
}

// Entries returns each value with its priority, in order.
func (q *Queue) Entries() []QueueEntry {
	entries := q.h.entries.sortedEntries()
	qes := make([]QueueEntry, 0, len(entries))
	for _, e := range entries {
		qes = append(qes, QueueEntry{Value: e.value, Priority: -e.key})
	}
	return qes
}

// Len returns the number of values in the queue.
func (q *Queue) Len() int {
	return q.h.entries.Len()
}

// Flush removes every value.
func (q *Queue) Flush() {
	q.h.flush()
}
