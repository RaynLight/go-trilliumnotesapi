package trilium

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// defaultBaseURL is used when an empty base URL is supplied.
	defaultBaseURL = "http://localhost:8080"
	// apiPathPrefix is the ETAPI mount point on a Trilium server.
	apiPathPrefix = "/etapi"
	// version is the library version, surfaced in the default User-Agent.
	version          = "0.1.0"
	defaultUserAgent = "go-trilliumnotesapi/" + version + " (+https://github.com/RaynLight/go-trilliumnotesapi)"
	defaultTimeout   = 30 * time.Second
	// maxInlineResponse caps how much of a response body the buffered (*string /
	// *[]byte) decoders will read into memory, so a malfunctioning or hostile
	// server cannot exhaust client memory. Use the GetContentStream variants for
	// content larger than this.
	maxInlineResponse = 64 << 20 // 64 MiB
)

// service is the shared back-pointer embedded by every typed service. The
// concrete service types (NotesService, BranchesService, ...) are defined as
// `type XService service`, so they can be created by casting a single shared
// value without per-service allocation.
type service struct {
	client *Client
}

// Client is a Trilium ETAPI client. Construct it with New, Connect or Login.
// A Client is safe for concurrent use by multiple goroutines.
type Client struct {
	httpClient *http.Client
	baseURL    *url.URL // origin + "/etapi/", always with a trailing slash
	userAgent  string
	imageMode  ImageMode
	customHTTP bool // caller supplied their own *http.Client
	insecure   bool // allow plaintext http to non-loopback hosts

	mu    sync.RWMutex // guards token
	token string

	common service // shared with the services below via casting

	// Notes, Branches, Attributes, Attachments and Auth expose the ETAPI
	// endpoints grouped by resource.
	Notes       *NotesService
	Branches    *BranchesService
	Attributes  *AttributesService
	Attachments *AttachmentsService
	Auth        *AuthService
}

// New creates a Client for the given server base URL and ETAPI token. It does
// no I/O and only fails if the base URL or an option is invalid.
//
// The base URL should be the server origin (e.g. "http://localhost:8080"); the
// "/etapi" path is appended automatically. Pass an empty token when you intend
// to obtain one via Login.
func New(baseURL, token string, opts ...Option) (*Client, error) {
	c := &Client{
		httpClient: &http.Client{Timeout: defaultTimeout},
		userAgent:  defaultUserAgent,
		token:      token,
		imageMode:  ImageAsAttachment,
	}
	c.common.client = c
	c.Notes = (*NotesService)(&c.common)
	c.Branches = (*BranchesService)(&c.common)
	c.Attributes = (*AttributesService)(&c.common)
	c.Attachments = (*AttachmentsService)(&c.common)
	c.Auth = (*AuthService)(&c.common)

	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultBaseURL
	}
	u, err := normalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	c.baseURL = u

	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}

	// Protect the bearer token: on our own client, refuse redirects that change
	// origin (Go's stdlib otherwise keeps the Authorization header on a same-host
	// https->http downgrade). A caller-supplied client keeps its own policy.
	if !c.customHTTP && c.httpClient.CheckRedirect == nil {
		c.httpClient.CheckRedirect = sameOriginRedirect
	}
	if err := c.validateTransport(); err != nil {
		return nil, err
	}
	return c, nil
}

// sameOriginRedirect refuses any redirect whose scheme or host differs from the
// original request, which would otherwise leak the token (e.g. an https->http
// downgrade on the same host, which the stdlib does not strip).
func sameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	if len(via) >= 10 {
		return fmt.Errorf("trilium: stopped after 10 redirects")
	}
	orig := via[0].URL
	if req.URL.Scheme != orig.Scheme || req.URL.Host != orig.Host {
		return fmt.Errorf("trilium: refusing cross-origin redirect %s://%s -> %s://%s (would leak the ETAPI token)",
			orig.Scheme, orig.Host, req.URL.Scheme, req.URL.Host)
	}
	return nil
}

// validateTransport rejects sending the token in cleartext to a remote host
// unless the caller explicitly opted in with WithInsecureTransport. Plaintext to
// a loopback host (the common local-Trilium case) is always allowed.
func (c *Client) validateTransport() error {
	if c.insecure || c.baseURL.Scheme == "https" {
		return nil
	}
	if isLoopbackHost(c.baseURL.Hostname()) {
		return nil
	}
	return newConfigError("base URL %q uses plaintext http to a non-loopback host, which would send your ETAPI token in cleartext; use https, or pass WithInsecureTransport() to override", c.baseURL.String())
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// Connect creates a Client and verifies connectivity and the token by calling
// the /app-info endpoint. It is the friendliest one-call constructor.
func Connect(ctx context.Context, baseURL, token string, opts ...Option) (*Client, error) {
	c, err := New(baseURL, token, opts...)
	if err != nil {
		return nil, err
	}
	if _, err := c.Ping(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// Login creates a Client and exchanges a Trilium password for an ETAPI token
// via /auth/login, storing the token on the returned client.
func Login(ctx context.Context, baseURL, password string, opts ...Option) (*Client, error) {
	c, err := New(baseURL, "", opts...)
	if err != nil {
		return nil, err
	}
	if _, _, err := c.Auth.Login(ctx, password); err != nil {
		return nil, err
	}
	return c, nil
}

// SetToken sets the ETAPI token used for subsequent requests. It is safe to
// call concurrently with in-flight requests.
func (c *Client) SetToken(token string) {
	c.mu.Lock()
	c.token = token
	c.mu.Unlock()
}

// BaseURL returns the resolved base URL (origin + "/etapi/").
func (c *Client) BaseURL() string { return c.baseURL.String() }

// normalizeBaseURL parses raw, validates it has a scheme and host, and ensures
// the path ends with "/etapi/" so relative references resolve correctly.
func normalizeBaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, newConfigError("invalid base URL %q: %v", raw, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, newConfigError("base URL %q must include a scheme and host (e.g. http://localhost:8080)", raw)
	}
	p := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(p, apiPathPrefix) {
		p += apiPathPrefix
	}
	u.Path = p + "/"
	u.RawQuery = ""
	u.Fragment = ""
	return u, nil
}

// newRequest builds a JSON request. If body is non-nil it is JSON-encoded.
func (c *Client) newRequest(ctx context.Context, method, ref string, body any) (*http.Request, error) {
	u, err := c.baseURL.Parse(ref)
	if err != nil {
		return nil, fmt.Errorf("trilium: build request URL %q: %w", ref, err)
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("trilium: encode request body: %w", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	c.setHeaders(req)
	return req, nil
}

// newRawRequest builds a request with a raw (non-JSON) body, used for content
// upload/download. When binary is true the Content-Transfer-Encoding: binary
// header is added, as Trilium expects for binary payloads.
func (c *Client) newRawRequest(ctx context.Context, method, ref, contentType string, body io.Reader, binary bool) (*http.Request, error) {
	u, err := c.baseURL.Parse(ref)
	if err != nil {
		return nil, fmt.Errorf("trilium: build request URL %q: %w", ref, err)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if binary {
		req.Header.Set("Content-Transfer-Encoding", "binary")
	}
	req.Header.Set("Accept", "*/*")
	c.setHeaders(req)
	return req, nil
}

// setHeaders adds the User-Agent and (if set) the Authorization token. Trilium
// accepts the bare token as the Authorization header value.
func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("User-Agent", c.userAgent)
	c.mu.RLock()
	token := c.token
	c.mu.RUnlock()
	if token != "" {
		req.Header.Set("Authorization", token)
	}
}

// do executes req and decodes the response into v. The decoding depends on v:
//
//   - nil          — body is drained and discarded
//   - io.Writer    — body is streamed into v
//   - *string      — body is read as a UTF-8 string
//   - *[]byte      — body is read as raw bytes
//   - anything else — body is JSON-decoded into v
//
// A non-2xx status yields an *APIError. The returned *Response is non-nil
// whenever a response was received (including error statuses).
func (c *Client) do(req *http.Request, v any) (*Response, error) {
	httpResp, err := c.httpClient.Do(req)
	if err != nil {
		if cerr := req.Context().Err(); cerr != nil {
			return nil, cerr
		}
		return nil, fmt.Errorf("trilium: %s %s: %w", req.Method, req.URL, err)
	}
	defer httpResp.Body.Close()

	resp := &Response{Response: httpResp}
	if httpResp.StatusCode >= http.StatusBadRequest {
		return resp, parseAPIError(httpResp, req)
	}

	switch dst := v.(type) {
	case nil:
		_, _ = io.Copy(io.Discard, httpResp.Body)
	case io.Writer:
		if _, err := io.Copy(dst, httpResp.Body); err != nil {
			return resp, fmt.Errorf("trilium: %s %s: stream response: %w", req.Method, req.URL, err)
		}
	case *string:
		b, err := readLimited(httpResp.Body)
		if err != nil {
			return resp, fmt.Errorf("trilium: %s %s: read response: %w", req.Method, req.URL, err)
		}
		*dst = string(b)
	case *[]byte:
		b, err := readLimited(httpResp.Body)
		if err != nil {
			return resp, fmt.Errorf("trilium: %s %s: read response: %w", req.Method, req.URL, err)
		}
		*dst = b
	default:
		if err := json.NewDecoder(httpResp.Body).Decode(v); err != nil && err != io.EOF {
			return resp, fmt.Errorf("trilium: %s %s: decode response: %w", req.Method, req.URL, err)
		}
	}
	return resp, nil
}

// readLimited reads up to maxInlineResponse bytes, returning an error (rather
// than silently truncating) if the body is larger, so callers know to use a
// streaming variant instead of losing data.
func readLimited(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxInlineResponse+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxInlineResponse {
		return nil, fmt.Errorf("response exceeds %d bytes; use the GetContentStream variant", maxInlineResponse)
	}
	return b, nil
}
