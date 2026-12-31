package server

import (
	"bufio"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/coleifer/hueystore/resp"
)

func readInt(w *bufio.Writer, arg []byte, minval int64) (int64, bool) {
	i, err := strconv.ParseInt(string(arg), 10, 64)
	if err != nil || i < minval {
		resp.WriteError(w, fmt.Sprintf("invalid %q (must be >= %d)", arg, minval))
		return 0, false
	}
	return i, true
}

func readOptional(w *bufio.Writer, args [][]byte, i int) (int64, bool) {
	if len(args) <= i {
		return 0, true
	}
	return readInt(w, args[i], 0)
}

func readLimit(w *bufio.Writer, args [][]byte, i int) (int, bool) {
	n, ok := readOptional(w, args, i)
	return int(n), ok
}

func readTimeout(w *bufio.Writer, args [][]byte, i int) (<-chan time.Time, func(), bool) {
	ms, ok := readOptional(w, args, i)
	if !ok {
		return nil, nil, false
	}
	if ms == 0 {
		return nil, func() {}, true
	}
	t := time.NewTimer(time.Duration(ms) * time.Millisecond)
	return t.C, func() { t.Stop() }, true
}

func readFloat(w *bufio.Writer, arg []byte) (float64, bool) {
	f, err := strconv.ParseFloat(string(arg), 64)
	if err != nil || math.IsNaN(f) {
		resp.WriteError(w, fmt.Sprintf("invalid float %q", arg))
		return 0, false
	}
	return f, true
}

func readOptionalFloat(w *bufio.Writer, args [][]byte, i int) (float64, bool) {
	if len(args) <= i {
		return 0, true
	}
	return readFloat(w, args[i])
}
