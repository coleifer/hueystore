// Package store has the priority queue, schedule and KV implementations.
package store

import (
	"cmp"
	"container/heap"
	"slices"
	"sort"
)

type entry[K cmp.Ordered] struct {
	key   K
	seq   uint64
	value []byte
}

type entryHeap[K cmp.Ordered] []*entry[K]

var _ heap.Interface = (*entryHeap[int64])(nil)

type keyedHeap[K cmp.Ordered] struct {
	entries entryHeap[K]
	seq     uint64
}

func (kh *keyedHeap[K]) push(key K, value []byte) {
	kh.seq++
	heap.Push(&kh.entries, &entry[K]{key: key, value: value, seq: kh.seq})
}

func (kh *keyedHeap[K]) pop() ([]byte, bool) {
	if len(kh.entries) == 0 {
		return nil, false
	}
	it := heap.Pop(&kh.entries).(*entry[K])
	return it.value, true
}

func (kh *keyedHeap[K]) flush() {
	kh.entries = nil
}

func (h entryHeap[K]) Len() int {
	return len(h)
}

func (h entryHeap[K]) Less(i, j int) bool {
	if h[i].key == h[j].key {
		return h[i].seq < h[j].seq
	}
	return h[i].key < h[j].key
}

func (h entryHeap[K]) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *entryHeap[K]) Push(x any) {
	*h = append(*h, x.(*entry[K]))
}

func (h *entryHeap[K]) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	old[n-1] = nil // don't stop the GC from reclaiming the item eventually
	*h = old[0 : n-1]
	return it
}

func (h entryHeap[K]) peek(n int) [][]byte {
	cp := slices.Clone(h)
	sort.Sort(cp)
	if n <= 0 || n > len(cp) {
		n = len(cp)
	}

	result := make([][]byte, 0, n)
	for _, it := range cp[:n] {
		result = append(result, it.value)
	}
	return result
}
