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

func (w *PlayerManager) GetPlayerData(hash string) (json.RawMessage, error) {
	w.mu.RLock()
	player, exists := w.knownPlayers[hash]
	w.mu.RUnlock()

	if !exists {
		player = &Player{KeyHash: hash, Known: false}
	}

	return json.Marshal(player)
}

func (w *PlayerManager) AddPlayerMSError(keyHash string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if _, exists := w.knownPlayers[keyHash]; exists {
		return
	}

	w.knownPlayers[keyHash] = NewPlayerMSError(keyHash)
}

func (w *PlayerManager) AddPlayerAndCheckPoints(playerData *api.AuthResponse, serverInfo ServerInfo) (bool, string) {
	isWhitelisted := w.IsWhitelisted(playerData.KeyHash, playerData.Name)

	player := NewPlayer(playerData, isWhitelisted)

	w.mu.Lock()
	w.knownPlayers[playerData.KeyHash] = player
	w.mu.Unlock()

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

func (w *PlayerManager) Run(ctx context.Context) error {
	ticker := time.NewTicker(playerCacheTimeout)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			w.cleanupOldPlayers()
		}
	}
}

func (w *PlayerManager) cleanupOldPlayers() {
	w.mu.Lock()
	defer w.mu.Unlock()

	cutoff := time.Now().Add(-playerCacheTimeout)
	for hash, player := range w.knownPlayers {
		if player.DataTime.Before(cutoff) {
			delete(w.knownPlayers, hash)
		}
	}
}
