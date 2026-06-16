package trilium

import (
	"net/http"
	"time"
)

// ImageMode selects how embedded images are stored when a note is created or
// updated through the high-level helpers.
type ImageMode int

const (
	// ImageAsAttachment stores each embedded image as an attachment of the
	// owning note (role="image"). This mirrors how the Trilium editor itself
	// embeds images and is the default.
	ImageAsAttachment ImageMode = iota
	// ImageAsChildNote stores each embedded image as a child note of type
	// "image" instead of an attachment.
	ImageAsChildNote
)

// Option configures a Client. Options are applied in order by New, Connect and
// Login. An Option may return an error to reject invalid configuration.
type Option func(*Client) error

// WithHTTPClient sets the underlying *http.Client used for all requests. When
// you supply your own client, the library does not modify it — including its
// redirect policy — so you are responsible for not following credential-leaking
// redirects.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) error {
		if h == nil {
			return newConfigError("WithHTTPClient: http client must not be nil")
		}
		c.httpClient = h
		c.customHTTP = true
		return nil
	}
}

// WithInsecureTransport permits sending the ETAPI token over plaintext http to a
// non-loopback host. Without it, New/Connect/Login reject such base URLs because
// the token would travel in cleartext. Plaintext to loopback is always allowed.
func WithInsecureTransport() Option {
	return func(c *Client) error {
		c.insecure = true
		return nil
	}
}

// WithTimeout sets the request timeout on the client's *http.Client. It has no
// effect if a custom client is supplied afterwards via WithHTTPClient.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) error {
		if c.httpClient == nil {
			c.httpClient = &http.Client{}
		}
		c.httpClient.Timeout = d
		return nil
	}
}

// WithUserAgent overrides the User-Agent header sent with each request.
func WithUserAgent(ua string) Option {
	return func(c *Client) error {
		c.userAgent = ua
		return nil
	}
}

// WithBaseURL overrides the server base URL. The "/etapi" path prefix is added
// automatically if not already present.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) error {
		u, err := normalizeBaseURL(baseURL)
		if err != nil {
			return err
		}
		c.baseURL = u
		return nil
	}
}

// WithToken sets (or replaces) the ETAPI token.
func WithToken(token string) Option {
	return func(c *Client) error {
		c.SetToken(token)
		return nil
	}
}

// WithImageMode selects how embedded images are stored. The default is
// ImageAsAttachment.
func WithImageMode(mode ImageMode) Option {
	return func(c *Client) error {
		c.imageMode = mode
		return nil
	}
}
