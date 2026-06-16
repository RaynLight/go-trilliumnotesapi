package trilium

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// maxErrorBody bounds how much of an error response body we read, so a
// misbehaving server cannot make us buffer an unbounded amount of data.
const maxErrorBody = 1 << 20 // 1 MiB

// APIError is returned when the ETAPI server responds with a non-2xx status.
//
// The Status/Code/Message fields mirror the JSON error envelope that Trilium
// returns (e.g. {"status":404,"code":"NOTE_NOT_FOUND","message":"..."}). Use
// errors.As to recover it:
//
//	var apiErr *trilium.APIError
//	if errors.As(err, &apiErr) && apiErr.Code == "NOTE_NOT_FOUND" { ... }
//
// or the IsNotFound / IsUnauthorized / HasHTTPStatus / ErrorCode helpers.
type APIError struct {
	HTTPStatus int    `json:"-"`       // HTTP status code of the response
	Status     int    `json:"status"`  // status from the ETAPI envelope (usually == HTTPStatus)
	Code       string `json:"code"`    // machine-readable code, e.g. "NOTE_NOT_FOUND"
	Message    string `json:"message"` // human-readable message
	Method     string `json:"-"`       // HTTP method of the request
	URL        string `json:"-"`       // request URL
	RawBody    []byte `json:"-"`       // raw (truncated) response body
}

func (e *APIError) Error() string {
	if e.Code != "" || e.Message != "" {
		return fmt.Sprintf("trilium: %s %s: %d %s: %s", e.Method, e.URL, e.HTTPStatus, e.Code, e.Message)
	}
	return fmt.Sprintf("trilium: %s %s: HTTP %d", e.Method, e.URL, e.HTTPStatus)
}

// ConfigError indicates the client was configured incorrectly (bad base URL,
// nil HTTP client, and so on). It is returned before any request is made.
type ConfigError struct{ msg string }

func (e *ConfigError) Error() string { return "trilium: " + e.msg }

func newConfigError(format string, args ...any) error {
	return &ConfigError{msg: fmt.Sprintf(format, args...)}
}

// parseAPIError reads the (truncated) body of a failed response and builds an
// *APIError, decoding the JSON envelope into it when possible.
func parseAPIError(resp *http.Response, req *http.Request) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	e := &APIError{
		HTTPStatus: resp.StatusCode,
		Method:     req.Method,
		URL:        req.URL.String(),
		RawBody:    body,
	}
	if len(body) > 0 {
		_ = json.Unmarshal(body, e) // best effort; non-JSON bodies are left in RawBody
	}
	if e.Status == 0 {
		e.Status = resp.StatusCode
	}
	return e
}

// IsNotFound reports whether err is an *APIError with HTTP status 404.
func IsNotFound(err error) bool { return HasHTTPStatus(err, http.StatusNotFound) }

// IsUnauthorized reports whether err is an *APIError with HTTP status 401.
func IsUnauthorized(err error) bool { return HasHTTPStatus(err, http.StatusUnauthorized) }

// HasHTTPStatus reports whether err is an *APIError carrying the given HTTP status.
func HasHTTPStatus(err error, status int) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.HTTPStatus == status
	}
	return false
}

// ErrorCode returns the ETAPI error code (e.g. "NOTE_NOT_FOUND") if err is an
// *APIError, or "" otherwise.
func ErrorCode(err error) string {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code
	}
	return ""
}
