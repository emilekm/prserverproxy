package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/yourusername/bf2proxy/internal/server"
)

func main() {
	bindTo := flag.String("bindto", "127.0.0.1", "Bind to this interface")
	packetFilter := flag.String("packetfilter", "", "Only accept packets from this subnet")
	flag.Parse()

	logFile, err := os.OpenFile("proxylog.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Fatalf("Failed to open log file: %v", err)
	}
	defer logFile.Close()

	log.SetOutput(os.Stdout)
	log.SetFlags(log.Ldate | log.Ltime)

	filterNet := *packetFilter
	if filterNet == "" {
		filterNet = *bindTo + "/32"
	}

	_, ipNet, err := net.ParseCIDR(filterNet)
	if err != nil {
		log.Fatalf("Invalid packet filter: %v", err)
	}

	bindIP := net.ParseIP(*bindTo)
	if bindIP == nil {
		log.Fatalf("Invalid bind address: %s", *bindTo)
	}

	if !ipNet.Contains(bindIP) {
		log.Fatalf("Bad bind/filter configuration: bind address %s not in filter %s", *bindTo, filterNet)
	}

	srv := server.NewBF2MasterServer(*bindTo, ipNet)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	go func() {
		sig := <-sigChan
		log.Printf("Received signal: %v", sig)
		log.Println("Shutting down...")
		cancel()
	}()

	if err := srv.Start(ctx); err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}

	log.Println("Shutdown complete")
}
