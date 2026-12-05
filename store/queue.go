package store

type Queue struct {
	h keyedHeap[float64]
}

func (q *Queue) Push(value []byte, priority float64) {
	q.h.push(-priority, value)
}

func (q *Queue) Pop() ([]byte, bool) {
	return q.h.pop()
}

func (q *Queue) Peek(n int) [][]byte {
	return q.h.entries.peek(n)
}

func (q *Queue) Len() int {
	return q.h.entries.Len()
}

func (q *Queue) Flush() {
	q.h.flush()
}
