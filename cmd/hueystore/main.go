// Command hueystore runs the hueystore server.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/coleifer/hueystore/aof"
	"github.com/coleifer/hueystore/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:6377", "listen address")
	dir := flag.String("dir", "data", "data directory, empty for in-memory only")
	policy := flag.String("fsync", "everysec", "how often to fsync the log (always, everysec, never)")
	leaseTimeout := flag.Duration("leasetimeout", 5*time.Minute, "how long a worker may hold a task before it is dead-lettered (e.g. 5m)")
	compactMinSize := flag.Int64("compactmin", 16, "minimum aof size before compaction, in MB")
	maxEvents := flag.Int("maxevents", 10000, "maximum number of events to retain in-memory")
	password := flag.String("password", "", "server password")
	logDebug := flag.Bool("debug", false, "log debug messages")
	memory := flag.Bool("memory", false, "run in-memory without aof log (same as dir=\"\")")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(versionString())
		return
	}

	level := slog.LevelInfo
	if *logDebug {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	p, err := aof.ParsePolicy(*policy)
	if err != nil {
		logger.Error("invalid policy", "err", err)
		os.Exit(1)
	}
	if *leaseTimeout <= 0 {
		logger.Error("leasetimeout must be positive", "leasetimeout", *leaseTimeout)
		os.Exit(1)
	}
	if *maxEvents < 0 || *maxEvents > 1000000 {
		logger.Error("maxevents must be between 0 and 1000000", "maxevents", *maxEvents)
		os.Exit(1)
	}
	if *memory {
		*dir = ""
	}
	if *password == "" {
		*password = os.Getenv("HUEYSTORE_PASSWORD")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv, err := server.New(server.Config{
		Logger:         logger,
		Dir:            *dir,
		Fsync:          p,
		LeaseTimeout:   *leaseTimeout,
		CompactMinSize: *compactMinSize * (1 << 20),
		MaxEvents:      *maxEvents,
		Password:       *password,
	})
	if err != nil {
		logger.Error("server configuration failed", "err", err)
		os.Exit(1)
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		logger.Error("listen failed", "err", err)
		os.Exit(1)
	}

	closed := make(chan error, 1)
	go func() {
		<-ctx.Done()
		stop() // a second signal kills the process.
		logger.Info("shutting down")
		closed <- srv.Close()
	}()

	fsync := p.String()
	if *dir == "" {
		fsync = "disabled (memory)"
	}
	logger.Info("listening", "addr", ln.Addr().String(), "dir", *dir, "fsync", fsync, "version", versionString())
	if err := srv.Serve(ln); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
	// Serve returns nil once Close has closed the listener. Wait for Close
	// to finish with the log.
	if err := <-closed; err != nil {
		logger.Error("shutdown failed", "err", err)
		os.Exit(1)
	}
}

// version is set at build time with -ldflags "-X main.version=v1.2.3".
var version string

// versionString reports the version set at build time, falling back to the
// module version from the build info.
func versionString() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Version
	}
	return "unknown"
}
