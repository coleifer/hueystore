package store

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
)

// Lease store values handed to a worker but not ack'd.
type Lease struct {
	ID       uint64
	Value    []byte
	Priority float64
	Deadline int64
}

// Leases tracks leased values until they are ack'd or expire.
type Leases struct {
	lookup    map[uint64]Lease
	deadlines Schedule
	nextID    uint64
}

// NewLeases returns an empty Leases.
func NewLeases() *Leases {
	return &Leases{lookup: make(map[uint64]Lease)}
}

// Add records a lease on value that expires at deadline, and returns the ID.
func (ls *Leases) Add(value []byte, priority float64, deadline int64) uint64 {
	ls.nextID++
	id := ls.nextID
	lease := Lease{ID: id, Value: value, Priority: priority, Deadline: deadline}
	ls.lookup[id] = lease
	ls.deadlines.Add([]byte(strconv.FormatUint(id, 10)), deadline)
	return id
}

// Take removes a lease by ID and returns it.
func (ls *Leases) Take(id uint64) (Lease, bool) {
	lease, ok := ls.lookup[id]
	delete(ls.lookup, id)
	return lease, ok
}

// Ack removes the lease with the given ID and reports whether it existed.
func (ls *Leases) Ack(id uint64) bool {
	_, ok := ls.Take(id)
	return ok
}

// Expired removes and returns every lease whose deadline is before now.
func (ls *Leases) Expired(now int64) []Lease {
	leases := []Lease{}
	for _, b := range ls.deadlines.PopDue(now - 1) {
		id, err := strconv.ParseUint(string(b), 10, 64)
		if err != nil {
			panic(fmt.Sprintf("received invalid lease id: %v", id))
		}
		if l, ok := ls.lookup[id]; ok {
			if l.Deadline < now {
				leases = append(leases, l)
				delete(ls.lookup, id)
			}
		}
	}
	return leases
}

// Has reports whether the given lease is outstanding.
func (ls *Leases) Has(id uint64) bool {
	_, ok := ls.lookup[id]
	return ok
}

// Touch updates the Lease's deadline and adds a new schedule entry, returning
// false if the lease was not found.
func (ls *Leases) Touch(id uint64, deadline int64) bool {
	l, ok := ls.lookup[id]
	if !ok {
		return false
	}
	l.Deadline = deadline
	ls.lookup[id] = l
	ls.deadlines.Add([]byte(strconv.FormatUint(id, 10)), l.Deadline)
	return true
}

// Len returns the number of outstanding leases.
func (ls *Leases) Len() int {
	return len(ls.lookup)
}

// SetID sets the nextID value.
func (ls *Leases) SetID(id uint64) {
	ls.nextID = id
}

// Restore a Lease with its original ID.
func (ls *Leases) Restore(l Lease) uint64 {
	ls.lookup[l.ID] = l
	ls.deadlines.Add([]byte(strconv.FormatUint(l.ID, 10)), l.Deadline)
	if l.ID > ls.nextID {
		ls.nextID = l.ID
	}
	return l.ID
}

// All returns a sorted copy of the Leases.
func (ls *Leases) All() []Lease {
	leases := make([]Lease, 0, len(ls.lookup))
	for _, lease := range ls.lookup {
		leases = append(leases, lease)
	}
	slices.SortFunc(leases, func(a, b Lease) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return leases
}

// NextID returns the value of the next ID.
func (ls *Leases) NextID() uint64 {
	return ls.nextID
}

// Flush clears all leases.
func (ls *Leases) Flush() {
	ls.lookup = make(map[uint64]Lease)
	ls.deadlines.Flush()
}
