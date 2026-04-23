package proxies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/helpers"
	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
	"golang.org/x/sync/errgroup"
)

const (
	recentRequestTimeout         = 30 * time.Second
	recentRequestCleanupInterval = 30 * time.Second

	playerDataTopic = "playerdata"
)

type playerManager interface {
	ValidatePlayer(ctx context.Context, data *managers.PlayerAuthRequest, info managers.ServerInfo) (*managers.ValidationResult, error)
	GetPlayerData(hash string) (json.RawMessage, error)
	WhitelistHash(hash string) error
}

type AuthProxy struct {
	playerManager  playerManager
	serversManager serversManager

	localIP      string
	packetFilter *net.IPNet

	pool *requestsPool
}

func NewAuthProxy(
	playerManager playerManager,
	serversManager serversManager,
	localIP string,
	packetFilter *net.IPNet,
) *AuthProxy {
	return &AuthProxy{
		playerManager:  playerManager,
		serversManager: serversManager,
		localIP:        localIP,
		packetFilter:   packetFilter,
		pool:           newRequestsPool(recentRequestTimeout, 16),
	}
}

func (ap *AuthProxy) Run(ctx context.Context, port int) error {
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

	gerr, ctx := errgroup.WithContext(ctx)
	gerr.Go(func() error {
		<-ctx.Done()
		conn.Close()
		return nil
	})

	gerr.Go(func() error {
		return ap.listen(ctx, conn)
	})

	gerr.Go(func() error {
		return helpers.RunPeriodicTask(ctx, recentRequestCleanupInterval, func() {
			ap.pool.cleanup()
		})
	})

	return gerr.Wait()
}

func (ap *AuthProxy) listen(ctx context.Context, conn *net.UDPConn) error {
	buf := make([]byte, 16384)
	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			slog.Error("Error reading from UDP", "error", err)
			return err
		}

		if !ap.packetFilter.Contains(remoteAddr.IP) {
			continue
		}

		data := make([]byte, n)
		copy(data, buf[:n])

		go ap.handlePacket(ctx, conn, data, remoteAddr)
	}
}

func (ap *AuthProxy) handlePacket(ctx context.Context, conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
	dataStr := string(data)
	slog.Debug("Received packet in auth proxy", "from", addr.String(), "data", dataStr)

	topic, payload := splitPacket(dataStr)

	switch topic {
	case playerDataTopic:
		playerJSON, err := ap.playerManager.GetPlayerData(payload)
		if err != nil {
			slog.Error("Error getting player data", "error", err)
			return
		}

		packet := append([]byte(`\playerdata\\`), playerJSON...)
		conn.WriteToUDP(packet, addr)
		return
	case "addwhitelist":
		if err := ap.playerManager.WhitelistHash(payload); err != nil {
			slog.Error("Error adding to whitelist", "error", err)
		}
		return
	case "configuration":
		ap.handleConfiguration(payload, addr)
		return
	case "playerlist":
		ap.handlePlayerList(payload, addr)
		return
	}

	decoded := protocol.XorGameSpy(data)
	slog.Debug("Received xored packet in auth proxy", "from", addr.String(), "decoded", string(decoded))

	topic, _ = splitPacket(string(decoded))
	slog.Debug("Parsed topic from decoded packet", "topic", topic)

	switch topic {
	case "auth":
		ap.processAuthRequest(ctx, conn, string(decoded), addr)
		return
	case "disc", "ka":
		return
	}

	slog.Warn("Unknown auth message", "message", decoded)
}

func (ap *AuthProxy) handleConfiguration(data string, addr *net.UDPAddr) {
	parts := strings.Split(data, "\\")
	if len(parts) < 4 {
		slog.Warn("Invalid configuration packet")
		return
	}

	port, err := strconv.Atoi(parts[0])
	if err != nil {
		slog.Error("Invalid port in configuration", "error", err)
		return
	}

	serverIP := parts[1]
	licenseKey := parts[2]
	configJSON := parts[3]

	if licenseKey == "" {
		slog.Error("Error reading license key for server", "queryport", port)
		return
	}

	var config map[string]any
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		slog.Error("Error parsing configuration JSON", "error", err)
		return
	}

	server := ap.serversManager.GetOrNew(port)
	server.SetConfiguration(licenseKey, serverIP, config, addr)
}

func (ap *AuthProxy) handlePlayerList(data string, addr *net.UDPAddr) {
	parts := strings.Split(data, "\\")
	if len(parts) < 2 {
		slog.Warn("Invalid playerlist packet")
		return
	}

	port, err := strconv.Atoi(parts[0])
	if err != nil {
		slog.Error("Invalid port in playerlist", "error", err)
		return
	}

	var players []json.RawMessage
	if err := json.Unmarshal([]byte(parts[1]), &players); err != nil {
		slog.Error("Error parsing players JSON", "error", err)
		return
	}

	server := ap.serversManager.GetOrNew(port)
	server.SetPlayers(players, addr)
}

func (ap *AuthProxy) processAuthRequest(ctx context.Context, conn *net.UDPConn, data string, addr *net.UDPAddr) {
	request, err := parseAuthRequest(data)
	if err != nil {
		if errors.Is(err, errAuthPackerNotParsed) {
			slog.Error("Could not parse auth request", "data", data, "error", err)
		} else if errors.Is(err, errClientResponseNotParsed) {
			slog.Error("Error parsing client response", "error", err)
			ap.sendNotOkay(conn, request, addr)
		}
		return
	}

	gamespyPort := addr.Port
	server := ap.serversManager.GetOrNew(gamespyPort)

	info := server.GetServerInfo()
	if info.LicenseKey == "" {
		slog.Warn("Denied a player: server not ready", "keyhash", request.Response.KeyHash, "serverPort", gamespyPort)
		ap.sendNotOkay(conn, request, addr)
		return
	}

	if ap.pool.checkAndAdd(request.Resp) {
		return
	}

	playerAuthReq := &managers.PlayerAuthRequest{
		IP:              request.IP,
		ServerToken:     request.Ch,
		KeyHash:         request.Response.KeyHash,
		ClientToken:     request.Response.ClientToken,
		ValidationToken: request.Response.ValidationToken,
		Version:         info.Version,
		Mod:             info.Mod,
	}

	result, err := ap.playerManager.ValidatePlayer(ctx, playerAuthReq, info)
	if err != nil {
		slog.Error("Error connecting to masterserver. Join not denied.", "error", err)
		return
	}

	if result.Allow {
		ap.sendOkay(conn, request, addr)
	} else {
		ap.sendNotOkay(conn, request, addr)
		ap.sendJoinDeniedReport(conn, result.DenyData, server.PythonAddr())
	}
}

func (ap *AuthProxy) sendOkay(conn *net.UDPConn, request *authRequest, addr *net.UDPAddr) {
	msg := fmt.Sprintf("\\uok\\\\cd\\%s\\skey\\%s", request.Response.KeyHash, request.SKey)
	encoded := protocol.XorGameSpy([]byte(msg))
	conn.WriteToUDP(encoded, addr)
}

func (ap *AuthProxy) sendNotOkay(conn *net.UDPConn, request *authRequest, addr *net.UDPAddr) {
	msg := fmt.Sprintf("\\unok\\\\cd\\%s\\skey\\%s\\errmsg\\Invalid Session", request.Response.KeyHash, request.SKey)
	encoded := protocol.XorGameSpy([]byte(msg))
	conn.WriteToUDP(encoded, addr)
}

func (ap *AuthProxy) sendJoinDeniedReport(conn *net.UDPConn, data map[string]any, pythonAddr *net.UDPAddr) {
	if pythonAddr == nil {
		slog.Warn("Cannot send join denied report: Python address is nil")
		return
	}

	jsonData, err := json.Marshal(data)
	if err != nil {
		slog.Error("Error marshaling denied data", "error", err)
		return
	}

	msg := append([]byte("\\denied\\\\"), jsonData...)
	conn.WriteToUDP(msg, pythonAddr)
}

func splitPacket(data string) (topic, payload string) {
	parts := strings.SplitN(data, `\\`, 2)
	topic = strings.Trim(parts[0], `\`)
	if len(parts) == 2 {
		payload = parts[1]
	}
	return topic, payload
}
