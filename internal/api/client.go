package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/helpers"
	applog "github.com/emilekm/go-prserverproxy/internal/log"
	"github.com/emilekm/go-prserverproxy/internal/types"
)

const (
	URLProfileData = "https://servers.realitymod.com/api/auth/session"
	URLServerInfo  = "https://servers.realitymod.com/api/ServerInfo"
)

// ErrInvalidAuth indicates the API rejected the session as not found (HTTP 404),
// meaning the player's auth is invalid rather than the API being unreachable/erroring.
var ErrInvalidAuth = errors.New("invalid auth")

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

func (c *Client) ValidateSession(ctx context.Context, attempt types.AuthAttempt) (*types.PlayerProfile, error) {
	httpReq, err := c.postWithData(ctx, URLProfileData, attempt)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	slog.LogAttrs(ctx, slog.LevelDebug, "api_response",
		applog.URL(URLProfileData),
		applog.Status(resp.StatusCode),
	)

	if resp.StatusCode != http.StatusOK {
		slog.LogAttrs(ctx, slog.LevelDebug, "api_response_payload",
			applog.URL(URLProfileData),
			applog.Payload(helpers.Truncate(string(body), 200)),
		)
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("%w: HTTP %d: %s", ErrInvalidAuth, resp.StatusCode, string(body))
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	var authResp types.PlayerProfile
	if err := json.Unmarshal(body, &authResp); err != nil {
		return nil, err
	}

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	authResp.RawData = raw

	return &authResp, nil
}

func (c *Client) UpdateServerInfo(ctx context.Context, licenseKey string, snap types.ServerSnapshot) error {
	httpReq, err := c.postWithData(ctx, URLServerInfo, snap)
	if err != nil {
		return err
	}

	httpReq.Header.Set("PR-license-key", licenseKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	slog.LogAttrs(ctx, slog.LevelDebug, "api_response",
		applog.URL(URLServerInfo),
		applog.Status(resp.StatusCode),
	)

	if resp.StatusCode != http.StatusOK {
		slog.LogAttrs(ctx, slog.LevelDebug, "api_response_payload",
			applog.URL(URLServerInfo),
			applog.Payload(helpers.Truncate(string(body), 200)),
		)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

func (c *Client) postWithData(ctx context.Context, url string, data any) (*http.Request, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	slog.LogAttrs(ctx, slog.LevelDebug, "api_request",
		applog.URL(url),
		applog.Payload(helpers.Truncate(string(jsonData), 200)),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")

	return req, nil
}
