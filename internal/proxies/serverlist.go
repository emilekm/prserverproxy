package proxies

import (
	"bytes"
	"context"
	"log/slog"
	"net"

	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
)

const serverListBufSize = 4096

var (
	serverChallengePacket = []byte("\t\x00\x00\x00\x00battlefield2\x00")
)

type serversManager interface {
	GetOrNew(port int) *managers.Server
	FindByPythonAddr(addr *net.UDPAddr) *managers.Server
}

type ServerListProxy struct {
	serversManager serversManager
	localIP        string
	filter         *net.IPNet
}

func NewServerListProxy(manager serversManager, localIP string, packetFilter *net.IPNet) *ServerListProxy {
	p := &ServerListProxy{
		serversManager: manager,
		localIP:        localIP,
		filter:         packetFilter,
	}

	return p
}

func (p *ServerListProxy) Listen(ctx context.Context, port int) error {
	return listenAndServeUDP(ctx, "ServerList Proxy", p.localIP, port, serverListBufSize, p.filter,
		func(ctx context.Context, conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
			p.handlePacket(conn, data, addr)
		})
}

func (p *ServerListProxy) handlePacket(conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
	if bytes.Equal(data, serverChallengePacket) {
		response := []byte("\xfe\xfd\x09\x00\x00\x00\x00")
		_, err := conn.WriteToUDP(response, addr)
		if err != nil {
			slog.Error("Error sending server list response", "error", err)
		}
		return
	}

	if len(data) <= 5 {
		return
	}

	typ := data[0]
	server := p.serversManager.GetOrNew(addr.Port)

	switch typ {
	case 0x08:
		p.handleKeepAlive(server)
	case 0x03:
		p.handleServerInfo(server, data[5:])
	}
}

func (p *ServerListProxy) handleKeepAlive(server *managers.Server) {
	server.KeepAlive()
}

func (p *ServerListProxy) handleServerInfo(server *managers.Server, payload []byte) {
	properties, err := protocol.ParseServerInfo(payload)
	if err != nil {
		slog.Error("Error parsing server info", "error", err)
		return
	}
	server.ParseInfo(properties)
}
