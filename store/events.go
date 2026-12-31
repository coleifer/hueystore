package store

type Events struct {
	values   [][]byte
	held     int
	capacity int
	seq      uint64
}

func NewEvents(capacity int) *Events {
	return &Events{
		capacity: max(0, capacity),
	}
}

func (e *Events) Append(values ...[]byte) uint64 {
	for _, value := range values {
		e.seq++
		if e.capacity == 0 {
			continue
		}
		if e.values == nil {
			e.values = make([][]byte, e.capacity)
		}
		e.values[(e.seq-1)%uint64(e.capacity)] = value
		if e.held < e.capacity {
			e.held++
		}
	}
	return e.seq
}

func (e *Events) After(seq uint64) (uint64, [][]byte) {
	oldest := e.seq - uint64(e.held)
	if seq < oldest {
		seq = oldest
	}
	var values [][]byte
	for n := seq + 1; n <= e.seq; n++ {
		values = append(values, e.values[(n-1)%uint64(e.capacity)])
	}
	return e.seq, values
}

func (e *Events) Len() int {
	return e.held
}

func (e *Events) Flush() {
	clear(e.values)
	e.held = 0
}
