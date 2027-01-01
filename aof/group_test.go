package aof

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func openWith(t *testing.T, policy FsyncPolicy, sync func(*os.File) error) *Log {
	t.Helper()
	l, err := open(filepath.Join(t.TempDir(), "log"), policy, sync)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// within fails the test if fn takes longer than a few seconds.
func within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("gave up waiting for %s", what)
	}
}

func record(s string) [][]byte { return [][]byte{[]byte(s)} }

// slowDisk is an fsync that the test finishes by hand.
type slowDisk struct {
	started chan struct{} // Receives when a sync starts.
	finish  chan error    // Send to end it.
	once    sync.Once
}

func openSlow(t *testing.T) (*Log, *slowDisk) {
	t.Helper()
	d := &slowDisk{started: make(chan struct{}, 100), finish: make(chan error)}
	l := openWith(t, FsyncAlways, d.sync)
	t.Cleanup(d.release) // Runs before the log is closed.
	return l, d
}

// release lets every sync succeed from now on.
func (d *slowDisk) release() {
	d.once.Do(func() { close(d.finish) })
}

func (d *slowDisk) waitStarted(t *testing.T) {
	t.Helper()
	within(t, "a sync to start", func() { <-d.started })
}

func (d *slowDisk) sync(*os.File) error {
	d.started <- struct{}{}
	return <-d.finish
}

// startWait calls Wait in a goroutine, and returns once it is surely waiting.
func startWait(l *Log) chan error {
	waited := make(chan error, 1)
	go func() { waited <- l.Wait() }()
	time.Sleep(20 * time.Millisecond)
	return waited
}

func checkWaiting(t *testing.T, waited chan error, what string) {
	t.Helper()
	select {
	case err := <-waited:
		t.Fatalf("Wait returned %v %s", err, what)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestGroupCommit(t *testing.T) {
	// 50 writers share far fewer than 50 syncs.
	var syncs atomic.Int64
	l := openWith(t, FsyncAlways, func(*os.File) error {
		syncs.Add(1)
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	within(t, "50 writers", func() {
		var wg sync.WaitGroup
		for range 50 {
			wg.Go(func() {
				if err := l.Append(record("x")); err != nil {
					t.Error(err)
				}
				if err := l.Wait(); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
	})
	if n := syncs.Load(); n < 1 || n > 10 {
		t.Fatalf("%d syncs for 50 writers, want between 1 and 10", n)
	}
}

func TestWaitCoversAppend(t *testing.T) {
	l, disk := openSlow(t)
	l.Append(record("a"))
	disk.waitStarted(t)

	// b arrives during the sync, which does not cover it.
	within(t, "an append during a sync", func() { l.Append(record("b")) })
	waited := startWait(l)
	l.Append(record("c"))
	checkWaiting(t, waited, "when another record was appended")
	disk.finish <- nil
	disk.waitStarted(t)
	checkWaiting(t, waited, "after a sync that does not cover its record")

	disk.release()
	within(t, "the second sync", func() {
		if err := <-waited; err != nil {
			t.Error(err)
		}
	})
}

func TestWaitNothingToSync(t *testing.T) {
	never := func(*os.File) error {
		t.Error("synced with nothing appended")
		return nil
	}
	l := openWith(t, FsyncAlways, never)
	within(t, "Wait on an empty log", func() { l.Wait() })
}

func TestWaitOtherPolicies(t *testing.T) {
	for _, policy := range []FsyncPolicy{FsyncNever, FsyncEverySecond} {
		stuck := make(chan struct{})
		l := openWith(t, policy, func(*os.File) error {
			<-stuck
			return nil
		})
		l.Append(record("x"))
		within(t, policy.String(), func() { l.Wait() })
		close(stuck)
	}
}

func TestSyncError(t *testing.T) {
	bad := errors.New("disk on fire")
	l, disk := openSlow(t)
	l.Append(record("a"))
	disk.waitStarted(t)
	waited := startWait(l)
	disk.finish <- bad
	disk.release()

	within(t, "a failed sync", func() {
		if err := <-waited; !errors.Is(err, bad) {
			t.Errorf("Wait() = %v, want %v", err, bad)
		}
		// Every later call fails too.
		if err := l.Append(record("b")); !errors.Is(err, bad) {
			t.Errorf("Append() = %v, want %v", err, bad)
		}
		if err := l.Wait(); !errors.Is(err, bad) {
			t.Errorf("second Wait() = %v, want %v", err, bad)
		}
	})
}

func TestRewriteDuringSync(t *testing.T) {
	l, disk := openSlow(t)
	l.Append(record("a"))
	disk.waitStarted(t)
	waited := startWait(l)

	// The new file is already on disk, so nobody has to wait any longer.
	within(t, "a rewrite during a sync", func() {
		if err := l.Rewrite([][][]byte{record("a")}); err != nil {
			t.Error(err)
		}
	})
	within(t, "Wait after Rewrite", func() {
		if err := <-waited; err != nil {
			t.Error(err)
		}
	})

	// The sync of the old file fails, which no longer matters.
	disk.finish <- os.ErrClosed
	disk.release()
	within(t, "the new file", func() {
		if err := errors.Join(l.Append(record("b")), l.Wait()); err != nil {
			t.Error(err)
		}
	})
}

func TestRewriteWhileSyncing(t *testing.T) {
	l := openWith(t, FsyncAlways, (*os.File).Sync)
	within(t, "writers and rewrites together", func() {
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				for range 50 {
					if err := errors.Join(l.Append(record("x")), l.Wait()); err != nil {
						t.Error(err)
						return
					}
				}
			})
		}
		for range 20 {
			if err := l.Rewrite([][][]byte{record("snapshot")}); err != nil {
				t.Error(err)
			}
		}
		wg.Wait()
	})
}

func TestCloseReleasesWaiters(t *testing.T) {
	l, disk := openSlow(t)
	l.Append(record("a"))
	disk.waitStarted(t)
	within(t, "an append during a sync", func() { l.Append(record("b")) })
	waited := startWait(l)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		l.Close()
	}()
	time.Sleep(10 * time.Millisecond)
	disk.release()
	within(t, "Close", func() { <-closed })
	within(t, "a waiter after Close", func() { <-waited })
}
