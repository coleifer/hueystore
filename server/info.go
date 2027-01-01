package server

import (
	"bufio"
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coleifer/hueystore/resp"
)

func (s *Server) cmdInfo(ctx context.Context, w *bufio.Writer, args [][]byte) {
	var b strings.Builder
	var logBytes int64
	if s.log != nil {
		logBytes, _ = s.log.Size()
	}
	var writesDisabled int
	if s.logErr != nil {
		writesDisabled = 1
	}
	fmt.Fprintf(&b, "uptime_seconds:%d\r\n", int(time.Since(s.started).Seconds()))
	fmt.Fprintf(&b, "clients:%d\r\n", s.clients.Load())
	fmt.Fprintf(&b, "commands:%d\r\n", s.commands.Load())
	fmt.Fprintf(&b, "log_bytes:%d\r\n", logBytes)
	fmt.Fprintf(&b, "writes_disabled:%d\r\n", writesDisabled)
	for _, k := range slices.Sorted(maps.Keys(s.instances)) {
		inst := s.instances[k]
		fmt.Fprintf(&b, "instance_%s:queue=%d,schedule=%d,leases=%d,dlq=%d,results=%d,events=%d,running=%d,waiting=%d\r\n",
			url.QueryEscape(k), inst.queue.Len(), inst.schedule.Len(), inst.leases.Len(), len(inst.dlq), inst.kv.Len(), inst.events.Len(), inst.marks.Len(), len(inst.queueWaiters))
	}
	resp.WriteBulk(w, []byte(b.String()))
}
