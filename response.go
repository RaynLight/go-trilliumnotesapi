package trilium

import "net/http"

// Response wraps the standard *http.Response returned by an ETAPI call.
//
// It is returned by every transport-layer service method so callers can
// inspect status codes, headers, or the raw body when they need to. The
// embedded *http.Response may be nil if the request failed before a response
// was received (for example, a transport or context-cancellation error).
type Response struct {
	*http.Response
}
