package store

import (
	"cmp"
	"container/heap"
	"slices"
	"sort"
)

type entry[K cmp.Ordered, V any] struct {
	key   K
	seq   uint64
	value V
}

type entryHeap[K cmp.Ordered, V any] []*entry[K, V]

var _ heap.Interface = (*entryHeap[int64, any])(nil)

type keyedHeap[K cmp.Ordered, V any] struct {
	entries entryHeap[K, V]
	seq     uint64
}

func (kh *keyedHeap[K, V]) push(key K, value V) {
	kh.seq++
	heap.Push(&kh.entries, &entry[K, V]{key: key, value: value, seq: kh.seq})
}

func (kh *keyedHeap[K, V]) pop() (K, V, bool) {
	var zeroK K
	var zeroV V
	if len(kh.entries) == 0 {
		return zeroK, zeroV, false
	}
	it := heap.Pop(&kh.entries).(*entry[K, V])
	return it.key, it.value, true
}

func (kh *keyedHeap[K, V]) flush() {
	kh.entries = nil
}

func (kh *keyedHeap[K, V]) hasReady(k K) bool {
	return len(kh.entries) > 0 && kh.entries[0].key <= k
}

func (kh *keyedHeap[K, V]) popThrough(k K) []V {
	var result []V
	for kh.hasReady(k) {
		_, v, _ := kh.pop()
		result = append(result, v)
	}
	return result
}

func (h entryHeap[K, V]) Len() int {
	return len(h)
}

func (h entryHeap[K, V]) Less(i, j int) bool {
	if h[i].key == h[j].key {
		return h[i].seq < h[j].seq
	}
	return h[i].key < h[j].key
}

func (h entryHeap[K, V]) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *entryHeap[K, V]) Push(x any) {
	*h = append(*h, x.(*entry[K, V]))
}

func (h *entryHeap[K, V]) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	old[n-1] = nil // don't stop the GC from reclaiming the item eventually
	*h = old[0 : n-1]
	return it
}

func (h entryHeap[K, V]) peek(n int) []V {
	es := h.sortedEntries()
	if n <= 0 || n > len(es) {
		n = len(es)
	}

	result := make([]V, 0, n)
	for _, e := range es[:n] {
		result = append(result, e.value)
	}
	return result
}

func (h entryHeap[K, V]) sortedEntries() []entry[K, V] {
	cp := slices.Clone(h)
	sort.Sort(cp)
	result := make([]entry[K, V], 0, len(cp))
	for _, e := range cp {
		result = append(result, *e)
	}
	return result
}
