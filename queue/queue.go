package queue

import "container/heap"

type item struct {
	value    []byte
	priority float64
	sequence uint64
}

type itemHeap []*item

type Queue struct {
	items    itemHeap
	sequence uint64
}

func (q *Queue) Push(value []byte, priority float64) {
	q.sequence++
	heap.Push(&q.items, &item{value: value, priority: priority, sequence: q.sequence})
}

func (q *Queue) Pop() ([]byte, bool) {
	if len(q.items) == 0 {
		return nil, false
	}
	it := heap.Pop(&q.items).(*item)
	return it.value, true
}

func (q *Queue) Len() int {
	return len(q.items)
}

func (pq itemHeap) Len() int { return len(pq) }

func (pq itemHeap) Less(i, j int) bool {
	if pq[i].priority == pq[j].priority {
		return pq[i].sequence < pq[j].sequence
	}
	return pq[i].priority > pq[j].priority
}

func (pq itemHeap) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
}

func (pq *itemHeap) Push(x any) {
	*pq = append(*pq, x.(*item))
}

func (pq *itemHeap) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil // don't stop the GC from reclaiming the item eventually
	*pq = old[0 : n-1]
	return item
}
