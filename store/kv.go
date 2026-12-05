package store

import "maps"

type KV struct {
	data     map[string][]byte
	counters map[string]int64
}

func NewKV() *KV {
	return &KV{
		data:     make(map[string][]byte),
		counters: make(map[string]int64),
	}
}

func (kv *KV) Put(key string, value []byte) {
	kv.data[key] = value
}

func (kv *KV) Get(key string) ([]byte, bool) {
	v, ok := kv.data[key]
	return v, ok
}

func (kv *KV) Pop(key string) ([]byte, bool) {
	v, ok := kv.data[key]
	delete(kv.data, key)
	return v, ok
}

func (kv *KV) Delete(key string) bool {
	_, ok := kv.Pop(key)
	return ok
}

func (kv *KV) Has(key string) bool {
	_, ok := kv.data[key]
	return ok
}

func (kv *KV) PutIfEmpty(key string, value []byte) bool {
	if kv.Has(key) {
		return false
	}
	kv.data[key] = value
	return true
}

func (kv *KV) Len() int {
	return len(kv.data)
}

func (kv *KV) Incr(key string, amount int64) int64 {
	if amount != 0 {
		kv.counters[key] += amount
	}
	return kv.counters[key]
}

func (kv *KV) DeleteCounter(key string) {
	delete(kv.counters, key)
}

func (kv *KV) Flush() {
	kv.data = make(map[string][]byte)
}

func (kv *KV) FlushCounters() {
	kv.counters = make(map[string]int64)
}

func (kv *KV) Items() map[string][]byte {
	return maps.Clone(kv.data)
}
