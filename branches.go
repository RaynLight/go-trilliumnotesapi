package trilium

import (
	"context"
	"net/http"
	"net/url"
)

// BranchesService maps the branch-related ETAPI endpoints. A branch is the
// placement of a note under a parent; cloning a note means creating an extra
// branch. Access it via Client.Branches.
type BranchesService service

// Create creates a branch, i.e. places (or clones) a note under a parent
// (POST /branches).
func (s *BranchesService) Create(ctx context.Context, req *CreateBranchRequest) (*Branch, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPost, "branches", req)
	if err != nil {
		return nil, nil, err
	}
	var out Branch
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Get returns a branch by ID (GET /branches/{branchId}).
func (s *BranchesService) Get(ctx context.Context, branchID string) (*Branch, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodGet, "branches/"+url.PathEscape(branchID), nil)
	if err != nil {
		return nil, nil, err
	}
	var out Branch
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Update patches a branch (PATCH /branches/{branchId}). Only prefix,
// notePosition and isExpanded are updatable.
func (s *BranchesService) Update(ctx context.Context, branchID string, req *UpdateBranchRequest) (*Branch, *Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPatch, "branches/"+url.PathEscape(branchID), req)
	if err != nil {
		return nil, nil, err
	}
	var out Branch
	resp, err := s.client.do(httpReq, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Delete deletes a branch (DELETE /branches/{branchId}). Deleting a note's last
// branch deletes the note.
func (s *BranchesService) Delete(ctx context.Context, branchID string) (*Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodDelete, "branches/"+url.PathEscape(branchID), nil)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}

// RefreshOrdering asks the server to recompute note ordering under a parent
// after notePosition changes (POST /refresh-note-ordering/{parentNoteId}).
func (s *BranchesService) RefreshOrdering(ctx context.Context, parentNoteID string) (*Response, error) {
	httpReq, err := s.client.newRequest(ctx, http.MethodPost, "refresh-note-ordering/"+url.PathEscape(parentNoteID), nil)
	if err != nil {
		return nil, err
	}
	return s.client.do(httpReq, nil)
}
