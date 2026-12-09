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
