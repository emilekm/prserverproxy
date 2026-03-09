package serverlist

import (
	"context"
	"fmt"
	"log/slog"
	"net"

	"github.com/emilekm/go-prserverproxy/internal/manager"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
)

type serversManager interface {
	GetOrNew(port int) *manager.Server
}

type ServerListProxy struct {
	serversManager serversManager

	localIP      string
	packetFilter *net.IPNet

	conn *net.UDPConn
}

func NewServerListProxy(
	serversManager serversManager,
	localIP string,
	packetFilter *net.IPNet,
) *ServerListProxy {
	return &ServerListProxy{
		serversManager: serversManager,
		localIP:        localIP,
		packetFilter:   packetFilter,
	}
}

func (slp *ServerListProxy) Listen(ctx context.Context, port int) error {
	addr := &net.UDPAddr{
		IP:   net.ParseIP(slp.localIP),
		Port: port,
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to bind server list proxy: %w", err)
	}
	defer conn.Close()

	slp.conn = conn

	slog.Info("ServerList Proxy bound", "ip", slp.localIP, "port", port)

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

			go slp.handlePacket(data, remoteAddr)
		}
	}
}

func (slp *ServerListProxy) handlePacket(data []byte, addr *net.UDPAddr) {
	if !slp.packetFilter.Contains(addr.IP) {
		return
	}

	if len(data) == 11 && string(data) == "\t\x00\x00\x00\x00battlefield2\x00" {
		response := []byte("\xfe\xfd\x09\x00\x00\x00\x00")
		_, err := slp.conn.WriteToUDP(response, addr)
		if err != nil {
			slog.Error("Error sending server list response", "error", err)
		}
		return
	}

	if len(data) <= 5 {
		return
	}

	typ := data[0]
	server := slp.serversManager.GetOrNew(addr.Port)

	switch typ {
	case 0x08:
		server.KeepAlive()

	case 0x03:
		properties, err := protocol.ParseServerInfo(data[5:])
		if err != nil {
			slog.Error("Error parsing server info", "error", err)
			return
		}
		server.ParseInfo(properties)
	}
}
