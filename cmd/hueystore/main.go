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

	"github.com/coleifer/hueystore/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:6377", "listen address")
	logDebug := flag.Bool("debug", false, "log debug messages")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version())
		return
	}

	level := slog.LevelInfo
	if *logDebug {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv, err := server.New(server.Config{Logger: logger})
	if err != nil {
		logger.Error("server configuration failed", "err", err)
		os.Exit(1)
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		logger.Error("listen failed", "err", err)
		os.Exit(1)
	}

	go func() {
		<-ctx.Done()
		logger.Info("shutting down")
		srv.Close()
	}()

	logger.Info("listening", "addr", ln.Addr().String(), "version", version())
	if err := srv.Serve(ln); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// version reports module version.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Version
	}
	return "unknown"
}
