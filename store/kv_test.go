package store

import (
	"cmp"
	"fmt"
	"slices"
	"testing"
	"time"
)

func checkGet(t *testing.T, kv *KV, key, want string) {
	t.Helper()
	if v, ok := kv.Get(key); !ok || string(v) != want {
		t.Fatalf("Get(%q) = %q, %v, want %q, true", key, v, ok, want)
	}
}

func checkMissing(t *testing.T, kv *KV, key string) {
	t.Helper()
	if v, ok := kv.Get(key); ok {
		t.Fatalf("Get(%q) = %q, want missing", key, v)
	}
}

func put(kv *KV, key, value string) {
	kv.Put(key, []byte(value), 0)
}

func TestKV(t *testing.T) {
	kv := NewKV()

	checkMissing(t, kv, "k1")
	checkLen(t, kv, 0)
	put(kv, "k1", "v1")
	checkGet(t, kv, "k1", "v1")

	put(kv, "k1", "v2")
	checkGet(t, kv, "k1", "v2")
	checkLen(t, kv, 1)

	checkMissing(t, kv, "k2")
	v, ok := kv.Pop("k1")
	if !ok || string(v) != "v2" {
		t.Fatalf("Pop(k1) = %q, want v2", v)
	}
	v, ok = kv.Pop("k1")
	if ok {
		t.Fatalf("Pop(k1) = %q, want missing", v)
	}

	checkLen(t, kv, 0)
	checkMissing(t, kv, "k1")
}

func TestKVPutIfEmpty(t *testing.T) {
	kv := NewKV()
	assertEqual(t, kv.PutIfEmpty("k1", []byte("v1"), 0), true)
	assertEqual(t, kv.PutIfEmpty("k1", []byte("v2"), 0), false)
	assertEqual(t, kv.Has("k1"), true)
	checkGet(t, kv, "k1", "v1")
	checkLen(t, kv, 1)

	assertEqual(t, kv.Delete("k1"), true)
	assertEqual(t, kv.Delete("k1"), false)
	assertEqual(t, kv.Has("k1"), false)
	checkMissing(t, kv, "k1")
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
	put(kv, "k1", "v1")
	put(kv, "k2", "v2")
	kv.Incr("i1", 1)
	kv.Incr("i2", 2)

	kv.Flush()
	checkMissing(t, kv, "k1")
	checkMissing(t, kv, "k2")
	checkLen(t, kv, 0)

	assertEqual(t, kv.Incr("i1", 2), 3) // Counters unaffected.
	kv.FlushCounters()
	assertEqual(t, kv.Incr("i1", 2), 2)
}

func TestKVItems(t *testing.T) {
	kv := NewKV()
	put(kv, "k1", "v1")
	put(kv, "k2", "v2")
	items := kv.Items()
	assertEqual(t, string(items["k1"]), "v1")
	assertEqual(t, string(items["k2"]), "v2")
	assertEqual(t, len(items), 2)
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func TestKVExpiry(t *testing.T) {
	clock := &fakeClock{t: time.UnixMilli(1000)}
	kv := NewKV()
	kv.now = clock.now

	kv.Put("short", []byte("s"), 2000)
	put(kv, "forever", "f")
	checkGet(t, kv, "short", "s")
	checkLen(t, kv, 2)

	clock.advance(time.Second) // now == deadline: still live
	checkGet(t, kv, "short", "s")

	clock.advance(time.Millisecond)
	checkMissing(t, kv, "short")
	assertEqual(t, kv.Has("short"), false)
	checkGet(t, kv, "forever", "f")
	checkLen(t, kv, 1)
	assertEqual(t, len(kv.Items()), 1)

	assertEqual(t, kv.PutIfEmpty("short", []byte("s2"), 0), true) // expired key counts as empty
	checkGet(t, kv, "short", "s2")
}

func TestSweep(t *testing.T) {
	clock := &fakeClock{t: time.UnixMilli(1000)}
	kv := NewKV()
	kv.now = clock.now

	kv.Put("a", []byte("1"), 2000)
	kv.Put("b", []byte("2"), 3000)
	kv.Put("c", []byte("3"), 2000)
	kv.Put("c", []byte("4"), 5000)
	kv.PutIfEmpty("d", []byte("4"), 2000)

	clock.advance(time.Second)
	assertEqual(t, kv.Sweep(), 0)
	assertEqual(t, len(kv.data), 4)

	clock.advance(time.Millisecond)
	assertEqual(t, kv.Sweep(), 2) // a and d
	assertEqual(t, len(kv.data), 2)
	checkMissing(t, kv, "a")
	checkGet(t, kv, "c", "4")

	clock.advance(time.Hour)
	assertEqual(t, kv.Sweep(), 2) // b and c
	assertEqual(t, len(kv.data), 0)
}

func TestKVEntries(t *testing.T) {
	clock := &fakeClock{t: time.UnixMilli(1000)}
	kv := NewKV()
	kv.now = clock.now
	kv.Put("live", []byte("v"), 5000)
	kv.Put("dead", []byte("d"), 1500)
	kv.Put("forever", []byte("f"), 0)
	clock.advance(time.Second)

	entries := kv.Entries()
	slices.SortFunc(entries, func(a, b KVEntry) int {
		return cmp.Compare(a.Key, b.Key)
	})
	var got []string
	for _, e := range entries {
		got = append(got, fmt.Sprintf("%s=%s@%d", e.Key, e.Value, e.Deadline))
	}
	checkStrings(t, "Entries()", got, []string{"forever=f@0", "live=v@5000"})
}

func TestKVCountersCopy(t *testing.T) {
	kv := NewKV()
	kv.Incr("c", 3)
	m := kv.Counters()
	assertEqual(t, m["c"], 3)
	assertEqual(t, len(m), 1)

	m["c"] = 100
	m["x"] = 1
	assertEqual(t, kv.Incr("c", 0), 3)
	assertEqual(t, len(kv.Counters()), 1)
}
