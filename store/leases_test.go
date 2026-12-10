package store

import (
	"slices"
	"testing"
)

func leaseIds(leases []Lease) []uint64 {
	var out []uint64
	for _, l := range leases {
		out = append(out, l.ID)
	}
	return out
}

func TestLeases(t *testing.T) {
	ls := NewLeases()
	assertEqual(t, ls.Add([]byte("l1"), 1, 10), 1)
	assertEqual(t, ls.Add([]byte("l2"), 2, 20), 2)
	assertEqual(t, ls.Add([]byte("l3"), 3, 30), 3)
	assertEqual(t, ls.Add([]byte("l4"), 4, 25), 4)
	assertEqual(t, ls.Len(), 4)
	assertEqual(t, ls.Ack(1), true)
	assertEqual(t, ls.Ack(1), false)
	assertEqual(t, ls.Len(), 3)

	all := ls.All()
	if got := leaseIds(all); !slices.Equal(got, []uint64{2, 3, 4}) {
		t.Fatalf("All() IDs = %v, want [2 3 4]", all)
	}

	exp := ls.Expired(20)
	assertEqual(t, len(exp), 0)
	assertEqual(t, ls.Len(), 3)

	exp = ls.Expired(30)
	if got := leaseIds(exp); !slices.Equal(got, []uint64{2, 4}) {
		t.Fatalf("Expired(30) IDs = %v, want [2 4]", got)
	}
	assertEqual(t, len(exp), 2)
	assertEqual(t, ls.Len(), 1)

	assertEqual(t, string(exp[1].Value), "l4")
	assertEqual(t, exp[1].Priority, 4.)
	assertEqual(t, exp[1].Deadline, int64(25))

	exp = ls.Expired(100)
	assertEqual(t, len(exp), 1)
	assertEqual(t, ls.Len(), 0)
}

func TestLeaseRestore(t *testing.T) {
	ls := NewLeases()
	assertEqual(t, ls.Restore(Lease{ID: 7, Value: []byte("v7"), Priority: 2, Deadline: 100}), 7)
	assertEqual(t, ls.Len(), 1)
	assertEqual(t, ls.Add([]byte("v8"), 0, 200), 8)

	ls.Restore(Lease{ID: 3, Value: []byte("v3"), Deadline: 50})
	assertEqual(t, ls.Add([]byte("v9"), 0, 300), 9)

	exp := ls.Expired(150)
	if got := leaseIds(exp); !slices.Equal(got, []uint64{3, 7}) {
		t.Fatalf("Expired(150) IDs = %v, want [3, 7]", got)
	}
	assertEqual(t, string(exp[1].Value), "v7")
	assertEqual(t, exp[1].Priority, 2.)
	assertEqual(t, ls.Ack(8), true)
}

func TestLeaseAll(t *testing.T) {
	ls := NewLeases()
	ls.Restore(Lease{ID: 5, Value: []byte("v5"), Deadline: 100})
	assertEqual(t, ls.Add([]byte("v6"), 0, 100), 6)
	ls.Restore(Lease{ID: 2, Value: []byte("v2"), Deadline: 100})
	assertEqual(t, ls.NextID(), 6)

	if got := leaseIds(ls.All()); !slices.Equal(got, []uint64{2, 5, 6}) {
		t.Fatalf("All() IDs = %v, want [2 5 6]", got)
	}
	ls.Ack(5)
	if got := leaseIds(ls.All()); !slices.Equal(got, []uint64{2, 6}) {
		t.Fatalf("All() IDs = %v, want [2 6]", got)
	}
}

func TestTouch(t *testing.T) {
	ls := NewLeases()
	id := ls.Add([]byte("v"), 0, 100)
	assertEqual(t, ls.Touch(id, 200), true)

	assertEqual(t, len(ls.Expired(150)), 0)
	assertEqual(t, ls.Has(id), true)
	if got := leaseIds(ls.Expired(250)); !slices.Equal(got, []uint64{id}) {
		t.Fatalf("Expired(250) IDs = %v, want [%d]", got, id)
	}
	assertEqual(t, ls.Touch(id, 300), false)
	assertEqual(t, ls.Has(id), false)
}
