package server

import (
	"maps"
	"slices"
	"strconv"
)

func fmtFloat(v float64) []byte {
	return []byte(strconv.FormatFloat(v, 'g', -1, 64))
}

func fmtInt(v int64) []byte {
	return []byte(strconv.FormatInt(v, 10))
}

func fmtUint(v uint64) []byte {
	return []byte(strconv.FormatUint(v, 10))
}

// snapshot builds a deterministic set of commands to regenerate the state of
// the server. Caller must hold s.mu.
func (s *Server) snapshot() [][][]byte {
	var cmds [][][]byte
	for _, name := range slices.Sorted(maps.Keys(s.instances)) {
		inst := s.instances[name]
		q := []byte(name)
		for _, e := range inst.queue.Entries() {
			cmds = append(cmds, [][]byte{[]byte("ENQ"), q, fmtFloat(e.Priority), e.Value})
		}
		for _, e := range inst.schedule.Entries() {
			cmds = append(cmds, [][]byte{[]byte("SADD"), q, fmtInt(e.Timestamp), e.Value, fmtFloat(e.Priority)})
		}
		for _, e := range inst.kv.Entries() {
			cmds = append(cmds, [][]byte{[]byte("PUTAT"), q, []byte(e.Key), e.Value, fmtInt(e.Deadline)})
		}
		counters := inst.kv.Counters()
		for _, k := range slices.Sorted(maps.Keys(counters)) {
			v := counters[k]
			if v != 0 {
				cmds = append(cmds, [][]byte{[]byte("INCR"), q, []byte(k), fmtInt(v)})
			}
		}
		for _, l := range inst.leases.All() {
			cmds = append(cmds, [][]byte{[]byte("LEASEADD"), q, fmtUint(l.ID), l.Value, fmtFloat(l.Priority), fmtInt(l.Deadline)})
		}
		for _, l := range inst.dlq {
			cmds = append(cmds, [][]byte{[]byte("DLQADD"), q, fmtUint(l.ID), l.Value, fmtFloat(l.Priority)})
		}
		cmds = append(cmds, [][]byte{[]byte("SETLEASEID"), q, fmtUint(inst.leases.NextID())})
	}
	return cmds
}

// compact rewrites the log as a snapshot of the current state. Caller must
// hold s.mu.
func (s *Server) compact() error {
	if s.log == nil {
		return nil
	}
	if s.logErr != nil {
		s.logger.Warn("compact: cannot compact, writes disabled", "err", s.logErr)
		return s.logErr
	}
	if err := s.log.Rewrite(s.snapshot()); err != nil {
		s.logger.Error("compact: compaction failed", "err", err)
		return err
	}
	size, err := s.log.Size()
	if err != nil {
		return err
	}
	s.baseSize = size
	return nil
}

func (s *Server) maybeCompact() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.log == nil {
		return false, nil
	}
	size, err := s.log.Size()
	if err != nil {
		return false, err
	}
	if size < s.compactMinSize || size < 2*s.baseSize {
		return false, nil
	}
	if err = s.compact(); err != nil {
		s.baseSize = size
		return false, err
	}
	return true, nil
}
