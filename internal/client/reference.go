package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ListServiceAccounts lists every service account, inactive ones included
func (c *Client) ListServiceAccounts(ctx context.Context) ([]ServiceAccount, error) {
	var out struct {
		Items []ServiceAccount `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, "/service-accounts", nil, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// ListPeers walks every page of GET /peers
func (c *Client) ListPeers(ctx context.Context) ([]Peer, error) {
	var all []Peer
	for page := 1; ; page++ {
		var out struct {
			Items []Peer `json:"items"`
			Total int    `json:"total"`
		}
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/peers?page=%d&per_page=100", page), nil, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Items...)
		if len(out.Items) == 0 || len(all) >= out.Total {
			return all, nil
		}
	}
}

func (c *Client) ListOidcConfigs(ctx context.Context) ([]OidcConfig, error) {
	var out []OidcConfig
	err := c.do(ctx, http.MethodGet, "/admin/sso/oidc", nil, &out)
	return out, err
}

func (c *Client) ListLdapConfigs(ctx context.Context) ([]LdapConfig, error) {
	var out []LdapConfig
	err := c.do(ctx, http.MethodGet, "/admin/sso/ldap", nil, &out)
	return out, err
}

func (c *Client) ListSamlConfigs(ctx context.Context) ([]SamlConfig, error) {
	var out []SamlConfig
	err := c.do(ctx, http.MethodGet, "/admin/sso/saml", nil, &out)
	return out, err
}

// SystemConfig is the subset of GET /system/config the data source flattens,
// the whole document is kept in Raw
type SystemConfig struct {
	MaxUploadSizeBytes int64   `json:"max_upload_size_bytes"`
	DemoMode           bool    `json:"demo_mode"`
	GuestAccessEnabled bool    `json:"guest_access_enabled"`
	OidcIssuer         *string `json:"oidc_issuer"`
	SearchEngine       *string `json:"search_engine"`
	StorageBackend     *string `json:"storage_backend"`
	Auth               struct {
		OidcEnabled       bool `json:"oidc_enabled"`
		LdapEnabled       bool `json:"ldap_enabled"`
		SsoEnabled        bool `json:"sso_enabled"`
		LocalLoginEnabled bool `json:"local_login_enabled"`
	} `json:"auth"`
	UI struct {
		HiddenNavItems []string `json:"hidden_nav_items"`
	} `json:"ui"`
	Scanners *struct {
		TrivyEnabled           bool `json:"trivy_enabled"`
		OpenscapEnabled        bool `json:"openscap_enabled"`
		DependencyTrackEnabled bool `json:"dependency_track_enabled"`
	} `json:"scanners"`
	Raw json.RawMessage `json:"-"`
}

func (c *Client) GetSystemConfig(ctx context.Context) (*SystemConfig, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, "/system/config", nil, &raw); err != nil {
		return nil, err
	}
	var out SystemConfig
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decoding system config: %w", err)
	}
	out.Raw = raw
	return &out, nil
}

// ListStorageBackends returns the storage backends this instance can store on
func (c *Client) ListStorageBackends(ctx context.Context) ([]string, error) {
	var out []string
	err := c.do(ctx, http.MethodGet, "/admin/storage-backends", nil, &out)
	return out, err
}

// GetWebhookJWKS returns the JSON Web Key Set receivers verify asymmetric
// webhook signatures with
func (c *Client) GetWebhookJWKS(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	err := c.do(ctx, http.MethodGet, "/webhooks/jwks", nil, &out)
	return out, err
}

// ExportConfig returns the config-as-code document of the given repositories,
// every repository when keys is empty. Credentials are secret_ref placeholders
func (c *Client) ExportConfig(ctx context.Context, keys []string) (json.RawMessage, error) {
	p := "/admin/config/export"
	if len(keys) > 0 {
		p += "?repositories=" + url.QueryEscape(strings.Join(keys, ","))
	}
	var out json.RawMessage
	err := c.do(ctx, http.MethodGet, p, nil, &out)
	return out, err
}
