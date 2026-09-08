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
}

// serverPacketHandler handles a type 0x0? server-list packet, given the
// server it belongs to and the packet payload following the 5-byte header.
type serverPacketHandler func(server *managers.Server, payload []byte)

type ServerListProxy struct {
	serversManager serversManager
	localIP        string
	filter         *net.IPNet

	packetHandlers map[byte]serverPacketHandler
}

func NewServerListProxy(manager serversManager, localIP string, packetFilter *net.IPNet) *ServerListProxy {
	p := &ServerListProxy{
		serversManager: manager,
		localIP:        localIP,
		filter:         packetFilter,
	}

	p.packetHandlers = map[byte]serverPacketHandler{
		0x08: p.handleKeepAlive,
		0x03: p.handleServerInfo,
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

	if handler, ok := p.packetHandlers[typ]; ok {
		handler(server, data[5:])
	}
}

func (p *ServerListProxy) handleKeepAlive(server *managers.Server, payload []byte) {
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
