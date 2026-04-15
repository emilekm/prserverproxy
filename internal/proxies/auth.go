package proxies

import (
	"context"
	"fmt"
	"log/slog"
	"net"
)

type AuthProxy struct {
	localIP string
}

func NewAuthProxy() *AuthProxy {
	return &AuthProxy{}
}

func (ap *AuthProxy) Listen(ctx context.Context, port int) error {
	addr := &net.UDPAddr{
		IP:   net.ParseIP(ap.localIP),
		Port: port,
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to bind auth proxy: %w", err)
	}
	defer conn.Close()

	slog.Info("Auth Proxy bound", "ip", ap.localIP, "port", port)

	go ap.cleanupRecentRequests(ctx)

	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			n, remoteAddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				continue
			}

			data := make([]byte, n)
			copy(data, buf[:n])

			go ap.handlePacket(ctx, conn, data, remoteAddr)
		}
	}
}
