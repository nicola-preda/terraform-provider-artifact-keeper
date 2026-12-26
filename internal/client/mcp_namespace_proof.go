package client

import (
	"context"
	"net/http"
	"net/url"
)

const namespaceProofsPath = "/admin/mcp/namespace-proofs"

// McpNamespaceProof mirrors a proof under /admin/mcp/namespace-proofs. The
// challenge is `{type, name, value}` for `dns` and `{url, content}` for `http`.
type McpNamespaceProof struct {
	ID            string            `json:"id"`
	Namespace     string            `json:"namespace"`
	Domain        string            `json:"domain"`
	Method        string            `json:"method"`
	Status        string            `json:"status"`
	LastError     *string           `json:"last_error"`
	CreatedAt     string            `json:"created_at"`
	LastCheckedAt *string           `json:"last_checked_at"`
	VerifiedAt    *string           `json:"verified_at"`
	Challenge     map[string]string `json:"challenge"`
}

type createMcpNamespaceProofRequest struct {
	Namespace string `json:"namespace"`
	Method    string `json:"method"`
}

func (c *Client) CreateMcpNamespaceProof(ctx context.Context, namespace, method string) (*McpNamespaceProof, error) {
	var out McpNamespaceProof
	if err := c.do(ctx, http.MethodPost, namespaceProofsPath, createMcpNamespaceProofRequest{Namespace: namespace, Method: method}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetMcpNamespaceProof(ctx context.Context, id string) (*McpNamespaceProof, error) {
	var out McpNamespaceProof
	if err := c.do(ctx, http.MethodGet, namespaceProofsPath+"/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteMcpNamespaceProof(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, namespaceProofsPath+"/"+url.PathEscape(id), nil, nil)
}

// VerifyMcpNamespaceProof checks the published record now. The answer is the
// proof with status `verified` or `failed`, `last_error` says why
func (c *Client) VerifyMcpNamespaceProof(ctx context.Context, id string) (*McpNamespaceProof, error) {
	var out McpNamespaceProof
	if err := c.do(ctx, http.MethodPost, namespaceProofsPath+"/"+url.PathEscape(id)+"/verify", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
