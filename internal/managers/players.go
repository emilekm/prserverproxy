package managers

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/helpers"
	"github.com/emilekm/go-prserverproxy/internal/types"
	syncmap "github.com/zolstein/sync-map"
)

type validateApiClient interface {
	ValidateSession(ctx context.Context, attempt types.AuthAttempt) (types.PlayerProfile, error)
}

type whitelistRepository interface {
	IsWhitelisted(keyHash, name string) bool
	WhitelistHash(hash string) error
}

const (
	playerCacheTimeout = 120 * time.Second
)

type PlayerAuthRequest = types.AuthAttempt

type PlayerManager struct {
	whitelist    whitelistRepository
	apiClient    validateApiClient
	knownPlayers *syncmap.Map[string, *Player]
}

func NewPlayerManager(apiClient validateApiClient, whitelist whitelistRepository) *PlayerManager {
	return &PlayerManager{
		whitelist:    whitelist,
		apiClient:    apiClient,
		knownPlayers: &syncmap.Map[string, *Player]{},
	}
}

func (pm *PlayerManager) WhitelistHash(hash string) error {
	return pm.whitelist.WhitelistHash(hash)
}

type ValidationResult struct {
	Allow    bool
	DenyData map[string]any
}

func (pm *PlayerManager) ValidatePlayer(ctx context.Context, playerAuth *PlayerAuthRequest, info ServerInfo) (*ValidationResult, error) {
	profile, err := pm.apiClient.ValidateSession(ctx, *playerAuth)
	if err != nil {
		pm.addPlayerMSError(playerAuth.KeyHash)
		return nil, fmt.Errorf("API validation failed: %w", err)
	}

	allow, reason := pm.addPlayerAndCheckPoints(profile, info.AllowVACBanned, info.MinimumTrust)

	result := &ValidationResult{
		Allow: allow,
	}

	if !allow {
		result.DenyData = profile.RawData
		result.DenyData["denyReason"] = reason
	}

	return result, nil
}

func (pm *PlayerManager) GetPlayerData(hash string) (json.RawMessage, error) {
	var player *Player
	var exists bool
	if player, exists = pm.knownPlayers.Load(hash); !exists {
		player = &Player{KeyHash: hash, Known: false}
	}

	return json.Marshal(player)
}

func (pm *PlayerManager) addPlayerMSError(keyHash string) {
	pm.knownPlayers.LoadOrStore(keyHash, NewPlayerMSError(keyHash))
}

func (pm *PlayerManager) addPlayerAndCheckPoints(playerData types.PlayerProfile, allowVACBanned bool, minimumTrust int) (bool, string) {
	isWhitelisted := pm.whitelist.IsWhitelisted(playerData.KeyHash, playerData.Name)

	player := NewPlayer(playerData, isWhitelisted)

	pm.knownPlayers.Store(playerData.KeyHash, player)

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
	return helpers.RunPeriodicTask(ctx, playerCacheTimeout, pm.cleanupOldPlayers)
}

func (pm *PlayerManager) cleanupOldPlayers() {
	helpers.CleanupStaleMapEntries(pm.knownPlayers, playerCacheTimeout, func(p *Player) time.Time {
		return p.DataTime
	})
}
