package trilium

import (
	"context"
	"net/http"
	"net/url"
)

// AuthService maps the authentication endpoints. Access it via Client.Auth.
type AuthService service

// Login exchanges a Trilium password for an ETAPI token (POST /auth/login) and,
// on success, stores the token on the client for subsequent requests. It also
// returns the token so the caller can persist it.
func (s *AuthService) Login(ctx context.Context, password string) (string, *Response, error) {
	body := map[string]string{"password": password}
	httpReq, err := s.client.newRequest(ctx, http.MethodPost, "auth/login", body)
	if err != nil {
		return "", nil, err
	}
	var out struct {
		AuthToken string `json:"authToken"`
	}
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return "", resp, err
	}
	if out.AuthToken != "" {
		s.client.SetToken(out.AuthToken)
	}
	return out.AuthToken, resp, nil
}

// Logout invalidates the current ETAPI token (POST /auth/logout) and clears it
// from the client.
func (s *AuthService) Logout(ctx context.Context) (*Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPost, "auth/logout", nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.do(httpReq, nil)
	if err != nil {
		return resp, err
	}
	s.client.SetToken("")
	return resp, nil
}

// AppInfo returns information about the running Trilium instance (GET /app-info).
func (c *Client) AppInfo(ctx context.Context) (*AppInfo, *Response, error) {
	httpReq, err := c.newRequest(ctx, http.MethodGet, "app-info", nil)
	if err != nil {
		return nil, nil, err
	}
	var out AppInfo
	resp, err := c.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Ping verifies connectivity and the token by fetching app info, returning just
// the AppInfo value.
func (c *Client) Ping(ctx context.Context) (*AppInfo, error) {
	info, _, err := c.AppInfo(ctx)
	return info, err
}

// CreateBackup creates a server-side database backup under the given name
// (PUT /backup/{backupName}).
func (c *Client) CreateBackup(ctx context.Context, backupName string) (*Response, error) {
	httpReq, err := c.newRequest(ctx, http.MethodPut, "backup/"+url.PathEscape(backupName), nil)
	if err != nil {
		return nil, err
	}
	return c.do(httpReq, nil)
}
