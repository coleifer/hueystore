package store

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

type item struct {
	value    []byte
	deadline int64 // Unix milliseconds, 0 = never.
}

func (i item) expired(now int64) bool {
	return i.deadline > 0 && i.deadline < now
}

// KV is a key/value store for task results and other data, with a
// separate set of integer counters. Create one with NewKV.
type KV struct {
	data     map[string]item
	counters map[string]int64
	expiries Schedule
	now      func() time.Time
}

// KVEntry is a live k/v pair with its deadline.
type KVEntry struct {
	Key      string
	Value    []byte
	Deadline int64 // Unix milliseconds
}

// NewKV returns an empty KV.
func NewKV() *KV {
	return &KV{
		data:     make(map[string]item),
		counters: make(map[string]int64),
		now:      time.Now,
	}
}

// Put sets key to value, replacing any existing value. The key expires at
// deadline, in Unix milliseconds, or never if deadline is 0. The store keeps
// value, so the caller must not modify it afterward.
func (kv *KV) Put(key string, value []byte, deadline int64) {
	kv.data[key] = item{value: value, deadline: deadline}
	if deadline > 0 {
		kv.expiries.Add([]byte(key), deadline)
	}
}

// Get returns the value at key and whether it exists.
func (kv *KV) Get(key string) ([]byte, bool) {
	i, ok := kv.data[key]
	if !ok || i.expired(kv.now().UnixMilli()) {
		return nil, false
	}
	return i.value, true
}

// Pop removes key and returns its value and whether it existed.
func (kv *KV) Pop(key string) ([]byte, bool) {
	v, ok := kv.Get(key)
	delete(kv.data, key)
	return v, ok
}

// Delete removes key and reports whether it existed.
func (kv *KV) Delete(key string) bool {
	_, ok := kv.Pop(key)
	return ok
}

// Has reports whether key exists.
func (kv *KV) Has(key string) bool {
	_, ok := kv.Get(key)
	return ok
}

// PutIfEmpty sets key to value only if key does not exist or has expired,
// and reports whether it did. deadline works as in Put.
func (kv *KV) PutIfEmpty(key string, value []byte, deadline int64) bool {
	if kv.Has(key) {
		return false
	}
	kv.Put(key, value, deadline)
	return true
}

// Len returns the number of live keys. Counters are not included.
func (kv *KV) Len() int {
	now := kv.now().UnixMilli()
	n := 0
	for _, it := range kv.data {
		if !it.expired(now) {
			n++
		}
	}
	return n
}

// Incr adds amount to the counter at key and returns the new value. A
// missing counter counts as 0, and an amount of 0 reads the counter
// without creating it.
func (kv *KV) Incr(key string, amount int64) int64 {
	if amount != 0 {
		kv.counters[key] += amount
	}
	return kv.counters[key]
}

// DeleteCounter removes the counter at key.
func (kv *KV) DeleteCounter(key string) {
	delete(kv.counters, key)
}

// Flush removes every key. Counters are not affected.
func (kv *KV) Flush() {
	kv.data = make(map[string]item)
	kv.expiries.Flush()
}

// FlushCounters removes every counter.
func (kv *KV) FlushCounters() {
	kv.counters = make(map[string]int64)
}

// Items returns a copy of every live key and value.
func (kv *KV) Items() map[string][]byte {
	entries := kv.Entries()
	out := make(map[string][]byte, len(entries))
	for _, e := range entries {
		out[e.Key] = e.Value
	}
	return out
}

// Sweep removes expired items from the store.
func (kv *KV) Sweep() int {
	var n int
	t := kv.now().UnixMilli()
	for _, k := range kv.expiries.PopDue(t - 1) {
		if it, ok := kv.data[string(k)]; ok && it.expired(t) {
			delete(kv.data, string(k))
			n++
		}
	}
	return n
}

// Entries returns each live kv pair with its deadline, sorted by key.
func (kv *KV) Entries() []KVEntry {
	now := kv.now().UnixMilli()
	out := make([]KVEntry, 0, len(kv.data))
	for k, it := range kv.data {
		if !it.expired(now) {
			out = append(out, KVEntry{Key: k, Value: it.value, Deadline: it.deadline})
		}
	}
	slices.SortFunc(out, func(a, b KVEntry) int {
		return cmp.Compare(a.Key, b.Key)
	})
	return out
}

// Counters returns a copy of the kv's counters.
func (kv *KV) Counters() map[string]int64 {
	return maps.Clone(kv.counters)
}
