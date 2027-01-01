// Package aof implements the append-only storage layer.
package aof

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/coleifer/hueystore/resp"
)

type FsyncPolicy int

const (
	FsyncEverySecond FsyncPolicy = iota
	FsyncAlways
	FsyncNever
)

var policyNames = [...]string{
	FsyncEverySecond: "everysec",
	FsyncAlways:      "always",
	FsyncNever:       "never",
}

type Log struct {
	path      string
	done      chan struct{}
	wg        sync.WaitGroup
	policy    FsyncPolicy
	closeOnce sync.Once
	closeErr  error
	fsync     func(*os.File) error
	cond      *sync.Cond
	appended  uint64
	synced    uint64
	closed    bool

	mu  sync.Mutex
	f   *os.File
	w   *bufio.Writer
	err error // set when Rewrite fails after the rename
}

func Open(path string, policy FsyncPolicy) (*Log, error) {
	return open(path, policy, (*os.File).Sync)
}

func open(path string, policy FsyncPolicy, fsync func(*os.File) error) (*Log, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}

	l := &Log{
		path:   path,
		done:   make(chan struct{}),
		policy: policy,
		fsync:  fsync,
		f:      f,
		w:      bufio.NewWriter(f),
	}
	l.cond = sync.NewCond(&l.mu)

	if policy == FsyncEverySecond {
		l.wg.Go(l.syncTimer)
	}

	if policy == FsyncAlways {
		l.wg.Go(l.syncLoop)
	}

	return l, nil
}

func (l *Log) syncTimer() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			l.mu.Lock()
			if err := l.fsync(l.f); err != nil && l.err == nil {
				l.err = err
			}
			l.mu.Unlock()
		case <-l.done:
			return
		}
	}
}

func (l *Log) syncLoop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for {
		for !l.closed && (l.synced == l.appended || l.err != nil) {
			l.cond.Wait()
		}
		if l.closed {
			return
		}
		f, target := l.f, l.appended
		l.mu.Unlock()
		err := l.fsync(f)
		l.mu.Lock()
		if f != l.f { // Rewrite swapped file.
			continue
		}
		if err != nil {
			l.err = err
		} else {
			l.synced = target
		}
		l.cond.Broadcast()
	}
}

func (l *Log) Wait() error {
	if l.policy != FsyncAlways {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	target := l.appended
	for l.synced < target && l.err == nil {
		l.cond.Wait()
	}
	return l.err
}

func (l *Log) Append(args [][]byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return l.err
	}
	resp.WriteBulks(l.w, args)
	if err := l.w.Flush(); err != nil {
		return err
	}
	if l.policy == FsyncAlways {
		l.appended++
		l.cond.Broadcast()
	}
	return nil
}

func (l *Log) Close() error {
	l.closeOnce.Do(func() {
		close(l.done)

		l.mu.Lock()
		l.closed = true
		l.cond.Broadcast()
		l.mu.Unlock()

		l.wg.Wait()
		l.mu.Lock()
		defer l.mu.Unlock()
		err := l.w.Flush()
		if err == nil {
			err = l.f.Sync()
		}
		if l.err == nil {
			l.err = err
		}
		l.synced = l.appended
		l.cond.Broadcast()

		l.closeErr = errors.Join(err, l.f.Close())
	})
	return l.closeErr
}

// Size returns the log's current size in bytes.
func (l *Log) Size() (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fi, err := l.f.Stat()
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

// Err returns the logs's error, if any.
func (l *Log) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

// writeFile writes cmds to path, syncs it, and returns the open file.
func writeFile(path string, cmds [][][]byte) (_ *os.File, err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(path)
		}
	}()
	w := bufio.NewWriter(f)
	for _, cmd := range cmds {
		resp.WriteBulks(w, cmd)
	}
	if err = w.Flush(); err != nil {
		return nil, err
	}
	if err = f.Sync(); err != nil {
		return nil, err
	}
	return f, nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Rewrite replaces the log with cmds. If it fails after the rename, Append
// returns the error until a Rewrite succeeds.
func (l *Log) Rewrite(cmds [][][]byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	tmp := l.path + ".tmp"
	f, err := writeFile(tmp, cmds)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, l.path); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	l.f.Close()
	l.f = f
	l.w.Reset(f)
	l.err = syncDir(filepath.Dir(l.path))
	l.synced = l.appended
	l.cond.Broadcast()
	return l.err
}

func ReadAll(path string) (cmds [][][]byte, dropped int64, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	size := st.Size()
	r := bufio.NewReader(f)

	var good int64

	for {
		args, err := resp.ReadCommand(r)
		if err == io.EOF {
			break
		}
		if err == io.ErrUnexpectedEOF {
			// Truncate to known good.
			if err := os.Truncate(path, good); err != nil {
				return nil, 0, err
			}
			return cmds, size - good, nil
		}
		if err != nil {
			return nil, 0, err
		}
		cmds = append(cmds, args)
		pos, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, 0, err
		}
		good = pos - int64(r.Buffered()) // Subtract what is sitting in buffer.
	}
	return cmds, 0, nil
}

func (p FsyncPolicy) String() string {
	if p < 0 || int(p) >= len(policyNames) {
		return fmt.Sprintf("FsyncPolicy(%d)", int(p))
	}
	return policyNames[p]
}

func ParsePolicy(s string) (FsyncPolicy, error) {
	for p, name := range policyNames {
		if s == name {
			return FsyncPolicy(p), nil
		}
	}
	return 0, fmt.Errorf("invalid fsync policy %q (want always, everysec, never)", s)
}
