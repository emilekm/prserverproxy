package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/emilekm/go-prserverproxy/internal/server"
)

func main() {
	bindTo := flag.String("bindto", "127.0.0.1", "Bind to this interface")
	packetFilter := flag.String("packetfilter", "", "Only accept packets from this subnet")
	flag.Parse()

	logFile, err := os.OpenFile("proxylog.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		slog.Error("Failed to open log file", "error", err)
		os.Exit(1)
	}
	defer logFile.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	filterNet := *packetFilter
	if filterNet == "" {
		filterNet = *bindTo + "/32"
	}

	_, ipNet, err := net.ParseCIDR(filterNet)
	if err != nil {
		slog.Error("Invalid packet filter", "error", err)
		os.Exit(1)
	}

	bindIP := net.ParseIP(*bindTo)
	if bindIP == nil {
		slog.Error("Invalid bind address", "address", *bindTo)
		os.Exit(1)
	}

	if !ipNet.Contains(bindIP) {
		slog.Error("Bad bind/filter configuration", "bind_address", *bindTo, "filter", filterNet)
		os.Exit(1)
	}

	srv := server.NewBF2MasterServer(*bindTo, ipNet)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	go func() {
		sig := <-sigChan
		slog.Info("Received signal", "signal", sig)
		slog.Info("Shutting down...")
		cancel()
	}()

	if err := srv.Start(ctx); err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}

	slog.Info("Shutdown complete")
}
