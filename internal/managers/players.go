package managers

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
)

type validateApiClient interface {
	ValidateSession(ctx context.Context, req *api.AuthRequest) (*api.AuthResponse, error)
}

const (
	playerCacheTimeout = 120 * time.Second
)

type PlayerAuthRequest = api.AuthRequest

type PlayerManager struct {
	*whitelist

	apiClient validateApiClient

	mu           sync.RWMutex
	knownPlayers map[string]*Player
}

func NewPlayerManager(apiClient validateApiClient) (*PlayerManager, error) {
	wl, err := newWhitelist("whitelist.txt", "whitelistnames.txt")
	if err != nil {
		return nil, fmt.Errorf("failed to initialize whitelist: %w", err)
	}

	return &PlayerManager{
		whitelist:    wl,
		apiClient:    apiClient,
		knownPlayers: make(map[string]*Player),
	}, nil
}

type ValidationResult struct {
	Allow    bool
	DenyData map[string]any
}

func (pm *PlayerManager) ValidatePlayer(ctx context.Context, playerAuth *PlayerAuthRequest, info ServerInfo) (*ValidationResult, error) {
	authResp, err := pm.apiClient.ValidateSession(ctx, playerAuth)
	if err != nil {
		pm.AddPlayerMSError(playerAuth.KeyHash)
		return nil, fmt.Errorf("API validation failed: %w", err)
	}

	allow, reason := pm.AddPlayerAndCheckPoints(authResp, info.AllowVACBanned, info.MinimumTrust)

	result := &ValidationResult{
		Allow: allow,
	}

	if !allow {
		result.DenyData = authResp.RawData
		result.DenyData["denyReason"] = reason
	}

	return result, nil
}

func (pm *PlayerManager) GetPlayerData(hash string) (json.RawMessage, error) {
	pm.mu.RLock()
	player, exists := pm.knownPlayers[hash]
	pm.mu.RUnlock()

	if !exists {
		player = &Player{KeyHash: hash, Known: false}
	}

	return json.Marshal(player)
}

func (pm *PlayerManager) AddPlayerMSError(keyHash string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if _, exists := pm.knownPlayers[keyHash]; exists {
		return
	}

	pm.knownPlayers[keyHash] = NewPlayerMSError(keyHash)
}

func (pm *PlayerManager) AddPlayerAndCheckPoints(playerData *api.AuthResponse, allowVACBanned bool, minimumTrust int) (bool, string) {
	isWhitelisted := pm.IsWhitelisted(playerData.KeyHash, playerData.Name)

	player := NewPlayer(playerData, isWhitelisted)

	pm.mu.Lock()
	pm.knownPlayers[playerData.KeyHash] = player
	pm.mu.Unlock()

	if isWhitelisted {
		return true, "Whitelisted"
	}

	if player.VACBanned && !allowVACBanned {
		return false, "Vac Banned"
	}

	if player.TrustLevel < minimumTrust {
		return false, fmt.Sprintf("Low trust. has: %d, required %d", player.TrustLevel, minimumTrust)
	}

	return true, ""
}

func (pm *PlayerManager) Run(ctx context.Context) error {
	ticker := time.NewTicker(playerCacheTimeout)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			pm.cleanupOldPlayers()
		}
	}
}

func (pm *PlayerManager) cleanupOldPlayers() {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	cutoff := time.Now().Add(-playerCacheTimeout)
	for hash, player := range pm.knownPlayers {
		if player.DataTime.Before(cutoff) {
			delete(pm.knownPlayers, hash)
		}
	}
}
