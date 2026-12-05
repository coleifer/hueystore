package store

import "testing"

func checkLookup(t *testing.T, name string, fn func(string) ([]byte, bool), k, expected string, expectOK bool) {
	t.Helper()
	v, ok := fn(k)
	if ok != expectOK || string(v) != expected {
		t.Fatalf("%s(%q) = %q, %v, expected %q, %v", name, k, v, ok, expected, expectOK)
	}
}

func TestKV(t *testing.T) {
	kv := NewKV()

	checkLookup(t, "Get", kv.Get, "k1", "", false)
	checkLen(t, kv, 0)
	kv.Put("k1", []byte("v1"))
	checkLookup(t, "Get", kv.Get, "k1", "v1", true)

	kv.Put("k1", []byte("v2"))
	checkLookup(t, "Get", kv.Get, "k1", "v2", true)
	checkLen(t, kv, 1)

	checkLookup(t, "Get", kv.Get, "k2", "", false)
	checkLookup(t, "Pop", kv.Pop, "k1", "v2", true)
	checkLookup(t, "Pop", kv.Pop, "k1", "", false)
	checkLen(t, kv, 0)
	checkLookup(t, "Get", kv.Get, "k1", "", false)
}

func TestKVPutIfEmpty(t *testing.T) {
	kv := NewKV()
	assertEqual(t, kv.PutIfEmpty("k1", []byte("v1")), true)
	assertEqual(t, kv.PutIfEmpty("k1", []byte("v2")), false)
	assertEqual(t, kv.Has("k1"), true)
	checkLookup(t, "Get", kv.Get, "k1", "v1", true)
	checkLen(t, kv, 1)

	assertEqual(t, kv.Delete("k1"), true)
	assertEqual(t, kv.Delete("k1"), false)
	assertEqual(t, kv.Has("k1"), false)
	checkLookup(t, "Get", kv.Get, "k1", "", false)
	checkLen(t, kv, 0)
}

func TestKVCounters(t *testing.T) {
	kv := NewKV()
	assertEqual(t, kv.Incr("k1", 1), 1)
	assertEqual(t, kv.Incr("k1", 2), 3)
	assertEqual(t, kv.Incr("k2", 0), 0)
	_, ok := kv.counters["k2"]
	assertEqual(t, ok, false) // No zero value written.

	assertEqual(t, kv.Incr("k2", -3), -3)
	assertEqual(t, kv.Incr("k2", 3), 0)
	_, ok = kv.counters["k2"]
	assertEqual(t, ok, true) // Stored now.

	kv.DeleteCounter("k1")
	assertEqual(t, kv.Incr("k1", 2), 2)
}

func TestKVFlush(t *testing.T) {
	kv := NewKV()
	kv.Put("k1", []byte("v1"))
	kv.Put("k2", []byte("v2"))
	kv.Incr("i1", 1)
	kv.Incr("i2", 2)

	kv.Flush()
	checkLookup(t, "Get", kv.Get, "k1", "", false)
	checkLookup(t, "Get", kv.Get, "k2", "", false)
	checkLen(t, kv, 0)

	assertEqual(t, kv.Incr("i1", 2), 3) // Counters unaffected.
	kv.FlushCounters()
	assertEqual(t, kv.Incr("i1", 2), 2)
}

func TestKVItems(t *testing.T) {
	kv := NewKV()
	kv.Put("k1", []byte("v1"))
	kv.Put("k2", []byte("v2"))
	items := kv.Items()
	assertEqual(t, string(items["k1"]), "v1")
	assertEqual(t, string(items["k2"]), "v2")
	assertEqual(t, len(items), 2)
}
