package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/types"
)

const (
	URLProfileData = "https://servers.realitymod.com/api/auth/session"
	URLServerInfo  = "https://servers.realitymod.com/api/ServerInfo"
)

type Client struct {
	httpClient *http.Client
}

func NewClient(timeout time.Duration) *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

type authRequest struct {
	IP              string `json:"ip"`
	ServerToken     string `json:"servertoken"`
	KeyHash         string `json:"keyhash"`
	ClientToken     string `json:"clienttoken"`
	ValidationToken string `json:"validationtoken"`
	Version         string `json:"version"`
	Mod             string `json:"mod"`
}

type authResponse struct {
	KeyHash    string `json:"keyHash"`
	Name       string `json:"name"`
	TrustLevel int    `json:"trustLevel"`
	VACBanned  bool   `json:"vacBanned"`
}

func (c *Client) ValidateSession(ctx context.Context, attempt types.AuthAttempt) (types.PlayerProfile, error) {
	req := authRequest{
		IP:              attempt.IP,
		ServerToken:     attempt.ServerToken,
		KeyHash:         attempt.KeyHash,
		ClientToken:     attempt.ClientToken,
		ValidationToken: attempt.ValidationToken,
		Version:         attempt.Version,
		Mod:             attempt.Mod,
	}

	httpReq, err := c.postWithData(ctx, URLProfileData, req)
	if err != nil {
		return types.PlayerProfile{}, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return types.PlayerProfile{}, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return types.PlayerProfile{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return types.PlayerProfile{}, fmt.Errorf("failed to read response: %w", err)
	}

	var parsed authResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return types.PlayerProfile{}, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return types.PlayerProfile{}, fmt.Errorf("failed to unmarshal raw response: %w", err)
	}

	return types.PlayerProfile{
		KeyHash:    parsed.KeyHash,
		Name:       parsed.Name,
		TrustLevel: parsed.TrustLevel,
		VACBanned:  parsed.VACBanned,
		RawData:    raw,
	}, nil
}

type serverInfoRequest struct {
	ServerIP   string            `json:"ServerIp"`
	QueryPort  int               `json:"QueryPort"`
	Properties map[string]string `json:"Properties"`
	Config     map[string]any    `json:"Config"`
	Players    []json.RawMessage `json:"Players"`
}

func (c *Client) UpdateServerInfo(ctx context.Context, licenseKey string, snap types.ServerSnapshot) error {
	req := serverInfoRequest{
		ServerIP:   snap.ServerIP,
		QueryPort:  snap.QueryPort,
		Properties: snap.Properties,
		Config:     snap.Config,
		Players:    snap.Players,
	}

	httpReq, err := c.postWithData(ctx, URLServerInfo, req)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("PR-license-key", licenseKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

func (c *Client) postWithData(ctx context.Context, url string, data any) (*http.Request, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")

	return req, nil
}
