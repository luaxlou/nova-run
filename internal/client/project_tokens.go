package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/luaxlou/glow-ops/internal/deploy"
)

type ProjectTokens struct {
	Names  []string `json:"names"`
	Apps   []string `json:"apps"`
	Deploy bool     `json:"deploy"`
}

func (c *Client) ListProjectTokens(ctx context.Context, project string) (ProjectTokens, error) {
	var result ProjectTokens
	err := c.projectTokenRequest(ctx, http.MethodGet, project, "", nil, &result)
	return result, err
}

func (c *Client) IssueProjectToken(ctx context.Context, project, name string, apps []string, deployAllowed bool) (string, error) {
	if deploy.ValidateAppName(name) != nil || name == "legacy" {
		return "", fmt.Errorf("invalid or reserved token name")
	}
	body, err := json.Marshal(struct {
		Name   string   `json:"name"`
		Apps   []string `json:"apps,omitempty"`
		Deploy bool     `json:"deploy,omitempty"`
	}{name, apps, deployAllowed})
	if err != nil {
		return "", err
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := c.projectTokenRequest(ctx, http.MethodPost, project, "", bytes.NewReader(body), &result); err != nil {
		return "", err
	}
	if result.Token == "" {
		return "", fmt.Errorf("Nova Agent did not return a token")
	}
	return result.Token, nil
}

func (c *Client) RevokeProjectToken(ctx context.Context, project, name string) error {
	if deploy.ValidateAppName(name) != nil {
		return fmt.Errorf("invalid token name")
	}
	return c.projectTokenRequest(ctx, http.MethodDelete, project, name, nil, nil)
}

func (c *Client) projectTokenRequest(ctx context.Context, method, project, name string, body io.Reader, result any) error {
	if deploy.ValidateAppName(project) != nil {
		return fmt.Errorf("invalid project name")
	}
	if err := ValidateTokenEndpoint(c.Endpoint); err != nil {
		return err
	}
	transport := &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	path := "/v1/project-tokens/" + url.PathEscape(project)
	if name != "" {
		path += "/" + url.PathEscape(name)
	}
	payload, err := c.doRequestWith(ctx, transport, method, path, body, "application/json")
	if err != nil {
		return err
	}
	var response struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(payload, &response); err != nil || !response.Success {
		return fmt.Errorf("invalid token management response from Nova Agent")
	}
	if result != nil {
		if err := json.Unmarshal(response.Data, result); err != nil {
			return fmt.Errorf("invalid token data from Nova Agent")
		}
	}
	return nil
}

func ValidateTokenEndpoint(address string) error {
	endpoint, err := url.Parse(address)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil {
		return fmt.Errorf("invalid Nova Agent endpoint")
	}
	hostname := endpoint.Hostname()
	if endpoint.Scheme != "https" && !(endpoint.Scheme == "http" &&
		(hostname == "localhost" || net.ParseIP(hostname).IsLoopback())) {
		return fmt.Errorf("token management requires HTTPS or a loopback endpoint")
	}
	return nil
}
