package managers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
	"github.com/emilekm/go-prserverproxy/internal/types"
)

type ValidationResult struct {
	Allow    bool
	DenyData map[string]any
}

func (s *Server) ValidatePlayer(ctx context.Context, data types.ValidatePlayer) (*ValidationResult, error) {
	info := s.GetServerInfo()

	profile, err := s.apiClient.ValidateSession(ctx, types.AuthAttempt{
		ValidatePlayer: data,
		Mod:            info.Mod,
		Version:        info.Version,
	})
	if err != nil {
		if errors.Is(err, api.ErrInvalidAuth) {
			return &ValidationResult{
				Allow: false,
				DenyData: map[string]any{
					"denyReason": "invalid auth",
					"keyHash":    data.KeyHash,
				},
			}, nil
		}

		s.addPlayerMSError(data.KeyHash)
		return nil, fmt.Errorf("API validation failed: %w", err)
	}

	player := s.addPlayer(*profile)

	allow, reason := runValidationRules(ruleContext{
		player:         player,
		allowVACBanned: info.AllowVACBanned,
		minimumTrust:   info.MinimumTrust,
	})

	result := &ValidationResult{
		Allow: allow,
	}

	if !allow {
		result.DenyData = profile.RawData
		result.DenyData["denyReason"] = reason
	}

	return result, nil
}

func (s *Server) GetPlayerData(keyHash string) *types.Player {
	p, exists := s.knownPlayers.Load(keyHash)
	if !exists {
		return &types.Player{PlayerProfile: types.PlayerProfile{KeyHash: keyHash}, Known: false}
	}
	return p
}

func (s *Server) addPlayerMSError(keyHash string) {
	s.knownPlayers.LoadOrStore(keyHash, &types.Player{
		PlayerProfile: types.PlayerProfile{
			KeyHash: keyHash,
		},
		Known:                    true,
		UnexpectedErrorVerifying: true,
		DataTime:                 time.Now(),
	})
}

func (s *Server) addPlayer(playerData types.PlayerProfile) *types.Player {
	// TODO: enable whitelist
	// isWhitelisted := s.whitelist.IsWhitelisted(playerData.KeyHash, playerData.Name)
	isWhitelisted := false

	player := &types.Player{
		PlayerProfile: playerData,
		Known:         true,
		Whitelisted:   isWhitelisted,
		DataTime:      time.Now(),
	}
	s.knownPlayers.Store(player.KeyHash, player)

	return player
}
