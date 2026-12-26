package client

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// claimMap decodes attribute_mapping keeping only string values. A provider
// bootstrapped from OIDC_* env vars also carries an internal env_owned_keys
// array there (artifact-keeper#7506), which is not a claim mapping
type claimMap map[string]string

func (m *claimMap) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if raw == nil {
		*m = nil
		return nil
	}
	out := make(claimMap, len(raw))
	for k, v := range raw {
		v = bytes.TrimSpace(v)
		if len(v) == 0 || v[0] != '"' {
			continue
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return err
		}
		out[k] = s
	}
	*m = out
	return nil
}

// OidcConfig mirrors OidcConfigResponse. client_secret is never returned;
// has_secret indicates whether one is set.
type OidcConfig struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	IssuerURL          string   `json:"issuer_url"`
	ClientID           string   `json:"client_id"`
	HasSecret          bool     `json:"has_secret"`
	Scopes             []string `json:"scopes"`
	AttributeMapping   claimMap `json:"attribute_mapping"`
	IsEnabled          bool     `json:"is_enabled"`
	AutoCreateUsers    bool     `json:"auto_create_users"`
	PkceEnabled        bool     `json:"pkce_enabled"`
	MapGroupsToGroups  bool     `json:"map_groups_to_groups"`
	AllowLegacyRsaKeys bool     `json:"allow_legacy_rsa_keys"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
}

// OidcConfigRequest is used for both create (POST) and update (PUT). Pointers
// distinguish "omit" from "set to zero value".
type OidcConfigRequest struct {
	Name               *string           `json:"name,omitempty"`
	IssuerURL          *string           `json:"issuer_url,omitempty"`
	ClientID           *string           `json:"client_id,omitempty"`
	ClientSecret       *string           `json:"client_secret,omitempty"`
	Scopes             []string          `json:"scopes,omitempty"`
	AttributeMapping   map[string]string `json:"attribute_mapping,omitempty"`
	IsEnabled          *bool             `json:"is_enabled,omitempty"`
	AutoCreateUsers    *bool             `json:"auto_create_users,omitempty"`
	PkceEnabled        *bool             `json:"pkce_enabled,omitempty"`
	MapGroupsToGroups  *bool             `json:"map_groups_to_groups,omitempty"`
	AllowLegacyRsaKeys *bool             `json:"allow_legacy_rsa_keys,omitempty"`
	// AttributeMappingReplace, when true, makes the update PUT replace the whole
	// attribute_mapping instead of merging. Update-only; not returned. The
	// resource sets it whenever it sends attribute_mapping, so the declared map
	// stays authoritative (a merge would leave removed keys behind).
	AttributeMappingReplace *bool `json:"attribute_mapping_replace,omitempty"`
}

func (c *Client) CreateOidcConfig(ctx context.Context, req OidcConfigRequest) (*OidcConfig, error) {
	var out OidcConfig
	if err := c.do(ctx, http.MethodPost, "/admin/sso/oidc", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetOidcConfig(ctx context.Context, id string) (*OidcConfig, error) {
	var out OidcConfig
	if err := c.do(ctx, http.MethodGet, "/admin/sso/oidc/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateOidcConfig keeps the non-string attribute_mapping values the server
// holds (`rp_initiated_logout`, `fetch_userinfo_groups`, `env_owned_keys`)
// when the request replaces the mapping, the provider only models the string
// claim mappings and a replace would otherwise wipe settings made in the UI
func (c *Client) UpdateOidcConfig(ctx context.Context, id string, req OidcConfigRequest) (*OidcConfig, error) {
	var body any = req
	if req.AttributeMapping != nil && req.AttributeMappingReplace != nil && *req.AttributeMappingReplace {
		var cur struct {
			AttributeMapping map[string]json.RawMessage `json:"attribute_mapping"`
		}
		if err := c.do(ctx, http.MethodGet, "/admin/sso/oidc/"+url.PathEscape(id), nil, &cur); err != nil {
			return nil, err
		}
		mapping := make(map[string]any, len(req.AttributeMapping)+len(cur.AttributeMapping))
		for k, v := range cur.AttributeMapping {
			if v = bytes.TrimSpace(v); len(v) > 0 && v[0] != '"' && string(v) != "null" {
				mapping[k] = v
			}
		}
		for k, v := range req.AttributeMapping {
			mapping[k] = v
		}
		body = struct {
			OidcConfigRequest
			AttributeMapping map[string]any `json:"attribute_mapping,omitempty"`
		}{req, mapping}
	}
	var out OidcConfig
	if err := c.do(ctx, http.MethodPut, "/admin/sso/oidc/"+url.PathEscape(id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteOidcConfig(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/admin/sso/oidc/"+url.PathEscape(id), nil, nil)
}

// OidcManagedGroup is the POST /admin/sso/oidc/{id}/groups response: a group
// owned by the OIDC provider, created without members ahead of first login.
type OidcManagedGroup struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	ExternalSource     string `json:"external_source"`
	ExternalProviderID string `json:"external_provider_id"`
}

type preprovisionOidcGroupRequest struct {
	Name string `json:"name"`
}

// PreprovisionOidcGroup is idempotent for the same provider and name. Remove
// the group with DeleteGroup.
func (c *Client) PreprovisionOidcGroup(ctx context.Context, providerID, name string) (*OidcManagedGroup, error) {
	var out OidcManagedGroup
	if err := c.do(ctx, http.MethodPost, "/admin/sso/oidc/"+url.PathEscape(providerID)+"/groups", preprovisionOidcGroupRequest{Name: name}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
