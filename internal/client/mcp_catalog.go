package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// McpCatalogPin is a `name@version` row of a Remote MCP catalog item
type McpCatalogPin struct {
	ID               string          `json:"id"`
	Version          string          `json:"version"`
	Status           string          `json:"status"`
	ContentDrift     json.RawMessage `json:"contentDrift"`
	EvaluationReason *string         `json:"evaluationReason"`
}

// McpCatalogItem is one upstream server name of a Remote MCP catalog
type McpCatalogItem struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Status string          `json:"status"`
	Pins   []McpCatalogPin `json:"pins"`
}

// Pin returns the item's pin of version, nil when there is none
func (i *McpCatalogItem) Pin(version string) *McpCatalogPin {
	for k := range i.Pins {
		if i.Pins[k].Version == version {
			return &i.Pins[k]
		}
	}
	return nil
}

// McpDecisionResult answers a pin or a decision
type McpDecisionResult struct {
	Item        McpCatalogItem `json:"item"`
	IngestError *string        `json:"ingestError"`
}

type mcpPinRequest struct {
	Name    string  `json:"name"`
	Version string  `json:"version"`
	Reason  *string `json:"reason,omitempty"`
}

type mcpDecisionRequest struct {
	Reason *string `json:"reason,omitempty"`
}

func mcpCatalogPath(key string) string {
	return "/repositories/" + url.PathEscape(key) + "/mcp/catalog"
}

// PinMcpServerVersion approves one version of a server name already in the
// catalog. Pinning again updates the reason
func (c *Client) PinMcpServerVersion(ctx context.Context, key, name, version string, reason *string) (*McpDecisionResult, error) {
	var out McpDecisionResult
	if err := c.do(ctx, http.MethodPost, mcpCatalogPath(key)+"/pins", mcpPinRequest{Name: name, Version: version, Reason: reason}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetMcpCatalogServer reads one server name (`namespace/name`) of the catalog
func (c *Client) GetMcpCatalogServer(ctx context.Context, key, name string) (*McpCatalogItem, error) {
	ns, n, ok := strings.Cut(name, "/")
	if !ok || ns == "" || n == "" {
		return nil, fmt.Errorf("MCP server name %q is not namespace/name", name)
	}
	var out McpCatalogItem
	if err := c.do(ctx, http.MethodGet, mcpCatalogPath(key)+"/servers/"+url.PathEscape(ns)+"/"+url.PathEscape(n), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DecideMcpCatalogRow approves, blocks or reopens a catalog row (a name or a pin)
func (c *Client) DecideMcpCatalogRow(ctx context.Context, key, id, decision string, reason *string) (*McpDecisionResult, error) {
	var out McpDecisionResult
	if err := c.do(ctx, http.MethodPost, mcpCatalogPath(key)+"/"+url.PathEscape(id)+"/"+url.PathEscape(decision), mcpDecisionRequest{Reason: reason}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
