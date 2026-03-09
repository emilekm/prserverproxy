package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
	"github.com/emilekm/go-prserverproxy/internal/auth"
	"github.com/emilekm/go-prserverproxy/internal/manager"
	"github.com/emilekm/go-prserverproxy/internal/serverlist"
	"golang.org/x/sync/errgroup"
)

const (
	authProxyPort       = 29910
	serverListProxyPort = 27900

	apiClientTimeout = 15 * time.Second
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	bindTo := flag.String("bindto", "127.0.0.1", "Bind to this interface")
	packetFilter := flag.String("packetfilter", "", "Only accept packets from this subnet")
	flag.Parse()

	logFile, err := os.OpenFile("proxylog.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open log file: %w", err)
	}
	defer logFile.Close()

	logger := slog.New(slog.NewTextHandler(io.MultiWriter(os.Stdout, logFile), nil))
	slog.SetDefault(logger)

	filterNet := *packetFilter
	if filterNet == "" {
		filterNet = *bindTo + "/32"
	}

	_, ipNet, err := net.ParseCIDR(filterNet)
	if err != nil {
		return fmt.Errorf("invalid packet filter subnet: %w", err)
	}

	bindIP := net.ParseIP(*bindTo)
	if bindIP == nil {
		return fmt.Errorf("invalid bind address: %s", *bindTo)
	}

	if !ipNet.Contains(bindIP) {
		return fmt.Errorf("bind address %s is not within packet filter subnet %s", *bindTo, filterNet)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	apiClient := api.NewClient(apiClientTimeout)
	serversManager := manager.NewServersManager(apiClient)
	playerManager, err := manager.NewPlayerManager()
	if err != nil {
		return fmt.Errorf("failed to initialize player manager: %w", err)
	}

	authProxy := auth.NewAuthProxy(
		playerManager,
		serversManager,
		apiClient,
		*bindTo,
		ipNet,
	)

	serverListProxy := serverlist.NewServerListProxy(
		serversManager,
		*bindTo,
		ipNet,
	)

	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return authProxy.Listen(ctx, authProxyPort)
	})

	g.Go(func() error {
		return serverListProxy.Listen(ctx, serverListProxyPort)
	})

	g.Go(func() error {
		return serversManager.Run(ctx)
	})

	g.Go(func() error {
		return playerManager.Run(ctx)
	})

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		sig := <-sigChan
		slog.Info("Received signal", "signal", sig)
		slog.Info("Shutting down...")
		cancel()
	}()

	err = g.Wait()
	if err != nil && err != context.Canceled {
		return fmt.Errorf("error during execution: %w", err)
	}

	slog.Info("Shutdown complete")
	return nil
}
