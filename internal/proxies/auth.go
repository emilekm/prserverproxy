package proxies

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
)

const (
	recentRequestTimeout = 30 * time.Second

	playerDataTopic = "playerdata"
)

type playerManager interface {
	GetPlayerData(hash string) (json.RawMessage, error)
	WhitelistHash(hash string) error
	AddPlayerAndCheckPoints(data *api.AuthResponse, info managers.ServerInfo) (bool, string)
	AddPlayerMSError(keyHash string)
}

type apiClient interface {
	ValidateSession(ctx context.Context, req *api.AuthRequest) (*api.AuthResponse, error)
}

type AuthProxy struct {
	playerManager  playerManager
	serversManager serversManager
	apiClient      apiClient

	localIP           string
	packetFilter      *net.IPNet
	maxRecentRequests int

	recentRequests   map[string]time.Time
	recentRequestsMu sync.Mutex
}

func NewAuthProxy(
	playerManager playerManager,
	serversManager serversManager,
	apiClient apiClient,
	localIP string,
	packetFilter *net.IPNet,
) *AuthProxy {
	return &AuthProxy{
		playerManager:     playerManager,
		serversManager:    serversManager,
		apiClient:         apiClient,
		localIP:           localIP,
		packetFilter:      packetFilter,
		maxRecentRequests: 16,
		recentRequests:    make(map[string]time.Time),
	}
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

			if !ap.packetFilter.Contains(remoteAddr.IP) {
				continue
			}

			data := make([]byte, n)
			copy(data, buf[:n])

			go ap.handlePacket(ctx, conn, data, remoteAddr)
		}
	}
}

func (ap *AuthProxy) handlePacket(ctx context.Context, conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
	slog.Debug("Received packet in auth proxy", "from", addr.String(), "data", data)

	topic, payload := splitPacket(data)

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

	topic, _ = splitPacket(decoded)

	switch topic {
	case "auth":
		ap.processAuthRequest(ctx, conn, decoded, addr)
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

func (ap *AuthProxy) processAuthRequest(ctx context.Context, conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
	request, err := parseAuthRequest(data)
	if err != nil {
		if errors.Is(err, errAuthPackerNotParsed) {
			slog.Warn("Could not parse auth request", "data", data, "error", err)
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

	if ap.checkAndAddRecentRequest(request.Resp) {
		return
	}

	authReq := &api.AuthRequest{
		IP:              request.IP,
		ServerToken:     request.Ch,
		KeyHash:         request.Response.KeyHash,
		ClientToken:     request.Response.ClientToken,
		ValidationToken: request.Response.ValidationToken,
		Version:         info.Version,
		Mod:             info.Mod,
	}

	authResp, err := ap.apiClient.ValidateSession(ctx, authReq)

	if err == nil {
		accept, reason := ap.playerManager.AddPlayerAndCheckPoints(
			authResp,
			info,
		)

		if accept {
			ap.sendOkay(conn, request, addr)
		} else {
			ap.sendNotOkay(conn, request, addr)
			ap.sendJoinDeniedReport(conn, authResp.RawData, server, reason)
		}
		return
	}

	ap.playerManager.AddPlayerMSError(request.Response.KeyHash)
	slog.Error("Error connecting to masterserver. Join not denied.", "error", err)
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

func (ap *AuthProxy) sendJoinDeniedReport(conn *net.UDPConn, data map[string]any, server *managers.Server, reason string) {
	pythonAddr := server.PythonAddr()
	if pythonAddr == nil {
		return
	}

	data["denyReason"] = reason
	jsonData, err := json.Marshal(data)
	if err != nil {
		slog.Error("Error marshaling denied data", "error", err)
		return
	}

	msg := append([]byte("\\denied\\\\"), jsonData...)
	conn.WriteToUDP(msg, pythonAddr)
}

func (ap *AuthProxy) checkAndAddRecentRequest(response string) (duplicate bool) {
	ap.recentRequestsMu.Lock()
	defer ap.recentRequestsMu.Unlock()

	if _, exists := ap.recentRequests[response]; exists {
		return true
	}
	ap.recentRequests[response] = time.Now()
	if len(ap.recentRequests) > ap.maxRecentRequests*2 {
		ap.cleanupExpiredRequests()
	}
	return false
}

func (ap *AuthProxy) cleanupExpiredRequests() {
	cutoff := time.Now().Add(-recentRequestTimeout)
	for key, timestamp := range ap.recentRequests {
		if timestamp.Before(cutoff) {
			delete(ap.recentRequests, key)
		}
	}
}

func (ap *AuthProxy) cleanupRecentRequests(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ap.recentRequestsMu.Lock()
			ap.cleanupExpiredRequests()
			ap.recentRequestsMu.Unlock()
		}
	}
}

func splitPacket(data []byte) (topic, payload string) {
	parts := bytes.SplitN(data, []byte(`\\`), 2)
	topic = string(bytes.TrimPrefix(parts[0], []byte(`\`)))
	if len(parts) == 2 {
		payload = string(parts[1])
	}
	return topic, payload
}
