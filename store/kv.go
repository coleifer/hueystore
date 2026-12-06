package store

import "maps"

// KV is a key/value store for task results and other data, with a
// separate set of integer counters. Create one with NewKV.
type KV struct {
	data     map[string][]byte
	counters map[string]int64
}

// NewKV returns an empty KV.
func NewKV() *KV {
	return &KV{
		data:     make(map[string][]byte),
		counters: make(map[string]int64),
	}
}

// Put sets key to value, replacing any existing value. The store keeps
// value, so the caller must not modify it afterward.
func (kv *KV) Put(key string, value []byte) {
	kv.data[key] = value
}

// Get returns the value at key and whether it exists.
func (kv *KV) Get(key string) ([]byte, bool) {
	v, ok := kv.data[key]
	return v, ok
}

// Pop removes key and returns its value and whether it existed.
func (kv *KV) Pop(key string) ([]byte, bool) {
	v, ok := kv.data[key]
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
	_, ok := kv.data[key]
	return ok
}

// PutIfEmpty sets key to value only if key does not exist, and reports
// whether it did.
func (kv *KV) PutIfEmpty(key string, value []byte) bool {
	if kv.Has(key) {
		return false
	}
	kv.data[key] = value
	return true
}

// Len returns the number of keys. Counters are not included.
func (kv *KV) Len() int {
	return len(kv.data)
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
	kv.data = make(map[string][]byte)
}

// FlushCounters removes every counter.
func (kv *KV) FlushCounters() {
	kv.counters = make(map[string]int64)
}

// Items returns a copy of every key and value.
func (kv *KV) Items() map[string][]byte {
	return maps.Clone(kv.data)
}
