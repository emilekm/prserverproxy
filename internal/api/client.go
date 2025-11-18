package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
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

type AuthRequest struct {
	IP              string `json:"ip"`
	ServerToken     string `json:"servertoken"`
	KeyHash         string `json:"keyhash"`
	ClientToken     string `json:"clienttoken"`
	ValidationToken string `json:"validationtoken"`
	Version         string `json:"version"`
	Mod             string `json:"mod"`
}

type AuthResponse struct {
	KeyHash    string         `json:"keyHash"`
	Name       string         `json:"name"`
	TrustLevel int            `json:"trustLevel"`
	VACBanned  bool           `json:"vacBanned"`
	RawData    map[string]any `json:"-"`
}

func (c *Client) ValidateSession(ctx context.Context, req *AuthRequest) (*AuthResponse, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", URLProfileData, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var rawResponse map[string]any
	if err := json.Unmarshal(body, &rawResponse); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	authResp := &AuthResponse{
		RawData: rawResponse,
	}

	if keyHash, ok := rawResponse["keyHash"].(string); ok {
		authResp.KeyHash = keyHash
	}
	if name, ok := rawResponse["name"].(string); ok {
		authResp.Name = name
	}
	if trustLevel, ok := rawResponse["trustLevel"].(float64); ok {
		authResp.TrustLevel = int(trustLevel)
	}
	if vacBanned, ok := rawResponse["vacBanned"].(bool); ok {
		authResp.VACBanned = vacBanned
	}

	return authResp, nil
}

type ServerInfoRequest struct {
	ServerIP   string            `json:"ServerIp"`
	QueryPort  int               `json:"QueryPort"`
	Properties map[string]string `json:"Properties"`
	Config     map[string]any    `json:"Config"`
	Players    []any             `json:"Players"`
}

func (c *Client) UpdateServerInfo(ctx context.Context, licenseKey string, req *ServerInfoRequest) error {
	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", URLServerInfo, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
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
