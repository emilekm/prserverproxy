package proxies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/helpers"
	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
	"github.com/emilekm/go-prserverproxy/internal/types"
	"golang.org/x/sync/errgroup"
)

const (
	recentRequestTimeout         = 30 * time.Second
	recentRequestCleanupInterval = 30 * time.Second

	authProxyBufSize = 16384
)

type playerManager interface {
	ValidatePlayer(ctx context.Context, data *types.AuthAttempt, info managers.ServerInfo) (*managers.ValidationResult, error)
	GetPlayerData(hash string) *types.Player
	WhitelistHash(hash string) error
}

type authMsgHandler func(ctx context.Context, conn *net.UDPConn, payload string, addr *net.UDPAddr) error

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
	gerr, ctx := errgroup.WithContext(ctx)

	gerr.Go(func() error {
		return listenAndServeUDP(ctx, "Auth Proxy", ap.localIP, port, authProxyBufSize, ap.packetFilter, ap.handlePacket)
	})

	gerr.Go(func() error {
		return helpers.RunPeriodicTask(ctx, recentRequestCleanupInterval, func() {
			ap.pool.cleanup()
		})
	})

	return gerr.Wait()
}

func (ap *AuthProxy) handlePacket(ctx context.Context, conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
	dataStr := string(data)
	slog.Debug("Received packet in auth proxy", "from", addr.String(), "data", dataStr)

	topic, payload := protocol.SplitTopic(dataStr)

	var handler authMsgHandler
	switch topic {
	case "playerdata":
		handler = ap.handlePlayerData
	case "addwhitelist":
		handler = ap.handleAddWhitelist
	case "configuration":
		handler = ap.handleConfiguration
	case "playerlist":
		handler = ap.handlePlayerList
	}

	if handler != nil {
		err := handler(ctx, conn, payload, addr)
		if err != nil {
			slog.Error("auth_proxy_plain", "error", err)
		}
		return
	}

	decoded := protocol.XorGameSpy(data)
	slog.Debug("Received xored packet in auth proxy", "from", addr.String(), "decoded", string(decoded))

	topic, payload = protocol.SplitTopic(string(decoded))

	switch topic {
	case "auth":
		handler = ap.processAuthRequest
	case "disc", "ka":
		return
	}

	if handler != nil {
		err := handler(ctx, conn, payload, addr)
		if err != nil {
			slog.Error("auth_proxy_decoded", "error", err)
		}
		return
	}

	slog.Warn("Unknown auth message", "message", decoded)
}

func (ap *AuthProxy) handlePlayerData(_ context.Context, conn *net.UDPConn, payload string, addr *net.UDPAddr) error {
	player := ap.playerManager.GetPlayerData(payload)
	playerJSON, err := json.Marshal(player)
	if err != nil {
		return fmt.Errorf("handle_player_data: %w", err)
	}

	packet := append([]byte(`\playerdata\\`), playerJSON...)
	conn.WriteToUDP(packet, addr)

	return nil
}

func (ap *AuthProxy) handleAddWhitelist(_ context.Context, conn *net.UDPConn, payload string, addr *net.UDPAddr) error {
	if err := ap.playerManager.WhitelistHash(payload); err != nil {
		return fmt.Errorf("error adding to whitelist: %w", err)
	}

	return nil
}

func (ap *AuthProxy) handleConfiguration(_ context.Context, conn *net.UDPConn, payload string, addr *net.UDPAddr) error {
	parts := protocol.SplitFields(payload)
	if len(parts) < 4 {
		return errors.New("invalid configuration packet")
	}

	port, err := strconv.Atoi(parts[0])
	if err != nil {
		return fmt.Errorf("invalid port in configuration: %w", err)
	}

	serverIP := parts[1]
	licenseKey := parts[2]
	configJSON := parts[3]

	if licenseKey == "" {
		return fmt.Errorf("error reading license key for server, queryport %d", port)
	}

	var config map[string]any
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		return fmt.Errorf("error parsing configuration JSON: %w", err)
	}

	server := ap.serversManager.GetOrNew(port)
	server.SetConfiguration(licenseKey, serverIP, config, addr)

	return nil
}

func (ap *AuthProxy) handlePlayerList(_ context.Context, conn *net.UDPConn, payload string, addr *net.UDPAddr) error {
	parts := protocol.SplitFields(payload)
	if len(parts) < 2 {
		return fmt.Errorf("invalid playerlist packet")
	}

	port, err := strconv.Atoi(parts[0])
	if err != nil {
		return fmt.Errorf("invalid port in playerlist: %w", err)
	}

	var players []json.RawMessage
	if err := json.Unmarshal([]byte(parts[1]), &players); err != nil {
		return fmt.Errorf("error parsing players JSON: %w", err)
	}

	server := ap.serversManager.GetOrNew(port)
	server.SetPlayers(players, addr)

	return nil
}

func (ap *AuthProxy) processAuthRequest(ctx context.Context, conn *net.UDPConn, data string, addr *net.UDPAddr) error {
	request, err := parseAuthRequest(data)
	if err != nil {
		if errors.Is(err, errAuthPacketNotParsed) {
			return fmt.Errorf("could not parse auth request, data %q: %w", data, err)
		} else if errors.Is(err, errClientResponseNotParsed) {
			ap.sendNotOkay(conn, request, addr)
			return err
		}
		return err
	}

	gamespyPort := addr.Port
	server := ap.serversManager.GetOrNew(gamespyPort)

	if server.LicenseKey() == "" {
		ap.sendNotOkay(conn, request, addr)
		return fmt.Errorf("denied a player: server not ready, keyhash %s, serverPort %d", request.Response.KeyHash, gamespyPort)
	}

	if ap.pool.checkAndAdd(request.Resp) {
		return nil
	}

	info := server.GetServerInfo()

	playerAuthReq := &types.AuthAttempt{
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
		return fmt.Errorf("error connecting to masterserver, join not denied: %w", err)
	}

	if result.Allow {
		ap.sendOkay(conn, request, addr)
	} else {
		ap.sendNotOkay(conn, request, addr)
		ap.sendJoinDeniedReport(conn, result.DenyData, server.PythonAddr())
	}

	return nil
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
