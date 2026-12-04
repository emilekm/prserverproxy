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
	applog "github.com/emilekm/go-prserverproxy/internal/log"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
	"github.com/emilekm/go-prserverproxy/internal/types"
	"golang.org/x/sync/errgroup"
)

const (
	recentRequestTimeout         = 30 * time.Second
	recentRequestCleanupInterval = 30 * time.Second

	authProxyBufSize = 16384
)

type authMsgHandler func(ctx context.Context, conn *net.UDPConn, payload string, addr *net.UDPAddr) error

type AuthProxy struct {
	serversManager serversManager

	localIP      string
	packetFilter *net.IPNet

	pool *requestsPool
}

func NewAuthProxy(
	serversManager serversManager,
	localIP string,
	packetFilter *net.IPNet,
) *AuthProxy {
	return &AuthProxy{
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
	slog.LogAttrs(ctx, slog.LevelDebug, "Received packet in auth proxy",
		applog.From(addr.String()),
		applog.Data(helpers.Truncate(dataStr, 200)),
	)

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
			slog.LogAttrs(ctx, slog.LevelError, "auth_proxy_plain",
				applog.Error(err),
			)
		}
		return
	}

	decoded := protocol.XorGameSpy(data)
	slog.LogAttrs(ctx, slog.LevelDebug, "Received xored packet in auth proxy",
		applog.From(addr.String()),
		applog.Decoded(helpers.Truncate(string(decoded), 200)),
	)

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
			slog.LogAttrs(ctx, slog.LevelError, "auth_proxy_decoded",
				applog.Error(err),
			)
		}
		return
	}

	slog.LogAttrs(ctx, slog.LevelWarn, "Unknown auth message",
		applog.Decoded(string(decoded)),
	)
}

func (ap *AuthProxy) handlePlayerData(_ context.Context, conn *net.UDPConn, payload string, addr *net.UDPAddr) error {
	serverConn := newServerConn(conn)

	server := ap.serversManager.FindByPythonAddr(addr)
	if server == nil {
		err := serverConn.SendPlayerData(addr, &types.Player{PlayerProfile: types.PlayerProfile{KeyHash: payload}, Known: false})
		if err != nil {
			return fmt.Errorf("handle_player_data_no_server: %w", err)
		}
		return fmt.Errorf("handle_player_data_no_server")
	}
	player := server.GetPlayerData(payload)
	err := serverConn.SendPlayerData(addr, player)
	if err != nil {
		return fmt.Errorf("handle_player_data: %w", err)
	}

	return nil
}

func (ap *AuthProxy) handleAddWhitelist(_ context.Context, conn *net.UDPConn, payload string, addr *net.UDPAddr) error {
	// TODO: fix whitelist
	// if err := ap.playerManager.WhitelistHash(payload); err != nil {
	// 	return fmt.Errorf("error adding to whitelist: %w", err)
	// }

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
	serverConn := newServerConn(conn)

	request, err := parseAuthRequest(data)
	if err != nil {
		if errors.Is(err, errAuthPacketNotParsed) {
			return fmt.Errorf("could not parse auth request, data %q: %w", data, err)
		} else if errors.Is(err, errClientResponseNotParsed) {
			err := serverConn.SendAuthDenied(addr, request.Response.KeyHash, request.SKey)
			if err != nil {
				return fmt.Errorf("auth_req_send_denied: %w", err)
			}
			return err
		}
		return err
	}

	gamespyPort := addr.Port
	server := ap.serversManager.GetOrNew(gamespyPort)

	if !server.IsReady() {
		err := serverConn.SendAuthOK(addr, request.Response.KeyHash, request.SKey)
		if err != nil {
			slog.LogAttrs(ctx, slog.LevelWarn, "auth_req_sv_not_ready",
				applog.Error(err),
			)
		}
		return fmt.Errorf("denied a player: server not ready, keyhash %s, serverPort %d", request.Response.KeyHash, gamespyPort)
	}

	if ap.pool.checkAndAdd(request.Resp) {
		return nil
	}

	result, err := server.ValidatePlayer(ctx, types.ValidatePlayer{
		IP:              request.IP,
		ServerToken:     request.Ch,
		KeyHash:         request.Response.KeyHash,
		ClientToken:     request.Response.ClientToken,
		ValidationToken: request.Response.ValidationToken,
	})

	if err != nil {
		return fmt.Errorf("auth_req_validate: %w", err)
	}

	if !result.Allow {
		err := serverConn.SendAuthDenied(addr, request.Response.KeyHash, request.SKey)
		if err != nil {
			slog.LogAttrs(ctx, slog.LevelWarn, "auth_req_send_denied",
				applog.Error(err),
			)
		}
		if result.DenyData == nil {
			slog.LogAttrs(ctx, slog.LevelInfo, "auth_req_session_not_found",
				slog.String("keyhash", request.Response.KeyHash),
				applog.GSPort(gamespyPort),
			)
			return nil
		}
		err = serverConn.SendJoinDeniedReport(server.PythonAddr(), result.DenyData)
		if err != nil {
			slog.LogAttrs(ctx, slog.LevelWarn, "auth_req_send_denied_report",
				applog.Error(err),
			)
		}
		return nil
	}

	err = serverConn.SendAuthOK(addr, request.Response.KeyHash, request.SKey)
	if err != nil {
		slog.LogAttrs(ctx, slog.LevelWarn, "auth_req_send_ok",
			applog.Error(err),
		)
	}

	return nil
}
