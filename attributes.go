package trilium

import (
	"context"
	"net/http"
	"net/url"
)

// AttributesService maps the attribute-related ETAPI endpoints. Attributes are
// labels (#name=value) or relations (~name pointing at a note). Access it via
// Client.Attributes.
type AttributesService service

// Create creates an attribute on a note (POST /attributes).
func (s *AttributesService) Create(ctx context.Context, req *CreateAttributeRequest) (*Attribute, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPost, "attributes", req)
	if err != nil {
		return nil, nil, err
	}
	var out Attribute
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Get returns an attribute by ID (GET /attributes/{attributeId}).
func (s *AttributesService) Get(ctx context.Context, attributeID string) (*Attribute, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodGet, "attributes/"+url.PathEscape(attributeID), nil)
	if err != nil {
		return nil, nil, err
	}
	var out Attribute
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Update patches an attribute (PATCH /attributes/{attributeId}).
func (s *AttributesService) Update(ctx context.Context, attributeID string, req *UpdateAttributeRequest) (*Attribute, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPatch, "attributes/"+url.PathEscape(attributeID), req)
	if err != nil {
		return nil, nil, err
	}
	var out Attribute
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Delete deletes an attribute (DELETE /attributes/{attributeId}).
func (s *AttributesService) Delete(ctx context.Context, attributeID string) (*Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodDelete, "attributes/"+url.PathEscape(attributeID), nil)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}
