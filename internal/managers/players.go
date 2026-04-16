package managers

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
)

const (
	playerCacheTimeout = 120 * time.Second
)

type PlayerManager struct {
	*whitelist

	mu           sync.RWMutex
	knownPlayers map[string]*Player
}

func NewPlayerManager() (*PlayerManager, error) {
	wl, err := newWhitelist("whitelist.txt", "whitelistnames.txt")
	if err != nil {
		return nil, fmt.Errorf("failed to initialize whitelist: %w", err)
	}

	return &PlayerManager{
		whitelist:    wl,
		knownPlayers: make(map[string]*Player),
	}, nil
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

func (pm *PlayerManager) AddPlayerAndCheckPoints(playerData *api.AuthResponse, serverInfo ServerInfo) (bool, string) {
	isWhitelisted := pm.IsWhitelisted(playerData.KeyHash, playerData.Name)

	player := NewPlayer(playerData, isWhitelisted)

	pm.mu.Lock()
	pm.knownPlayers[playerData.KeyHash] = player
	pm.mu.Unlock()

	if isWhitelisted {
		return true, "Whitelisted"
	}

	if player.VACBanned && !serverInfo.AllowVACBanned {
		return false, "Vac Banned"
	}

	if player.TrustLevel < serverInfo.MinimumTrust {
		return false, fmt.Sprintf("Low trust. has: %d, required %d", player.TrustLevel, serverInfo.MinimumTrust)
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
