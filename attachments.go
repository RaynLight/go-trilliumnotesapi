package trilium

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
)

// AttachmentsService maps the attachment-related ETAPI endpoints. Access it via
// Client.Attachments.
type AttachmentsService service

// Create creates an attachment owned by a note (POST /attachments). The binary
// payload is uploaded separately via PutContent; the request's Content field
// must be empty.
func (s *AttachmentsService) Create(ctx context.Context, req *CreateAttachmentRequest) (*Attachment, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPost, "attachments", req)
	if err != nil {
		return nil, nil, err
	}
	var out Attachment
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Get returns an attachment's metadata by ID (GET /attachments/{attachmentId}).
func (s *AttachmentsService) Get(ctx context.Context, attachmentID string) (*Attachment, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodGet, "attachments/"+url.PathEscape(attachmentID), nil)
	if err != nil {
		return nil, nil, err
	}
	var out Attachment
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Update patches an attachment (PATCH /attachments/{attachmentId}). Only role,
// mime, title and position are updatable.
func (s *AttachmentsService) Update(ctx context.Context, attachmentID string, req *UpdateAttachmentRequest) (*Attachment, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPatch, "attachments/"+url.PathEscape(attachmentID), req)
	if err != nil {
		return nil, nil, err
	}
	var out Attachment
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Delete deletes an attachment (DELETE /attachments/{attachmentId}).
func (s *AttachmentsService) Delete(ctx context.Context, attachmentID string) (*Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodDelete, "attachments/"+url.PathEscape(attachmentID), nil)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}

// GetContent returns an attachment's raw bytes (GET /attachments/{attachmentId}/content).
func (s *AttachmentsService) GetContent(ctx context.Context, attachmentID string) ([]byte, *Response, error) {
	httpReq, err := s.client.newRawRequest(ctx, http.MethodGet, "attachments/"+url.PathEscape(attachmentID)+"/content", "", nil, false)
	if err != nil {
		return nil, nil, err
	}
	var out []byte
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return out, resp, nil
}

// GetContentStream streams an attachment's content into w.
func (s *AttachmentsService) GetContentStream(ctx context.Context, attachmentID string, w io.Writer) (*Response, error) {
	httpReq, err := s.client.newRawRequest(ctx, http.MethodGet, "attachments/"+url.PathEscape(attachmentID)+"/content", "", nil, false)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, w)
}

// PutContent uploads an attachment's binary content
// (PUT /attachments/{attachmentId}/content). Trilium requires the body to be
// sent as application/octet-stream with Content-Transfer-Encoding: binary, so
// that is always used; the attachment's stored MIME type is set on the
// attachment record itself (via Create/Update), not by this upload.
func (s *AttachmentsService) PutContent(ctx context.Context, attachmentID string, data []byte) (*Response, error) {
	httpReq, err := s.client.newRawRequest(ctx, http.MethodPut, "attachments/"+url.PathEscape(attachmentID)+"/content", "application/octet-stream", bytes.NewReader(data), true)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}
