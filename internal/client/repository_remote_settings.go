package client

import (
	"context"
	"net/http"
	"net/url"
)

// Per-repository Remote (proxy) knobs stored in repository_config: one GET/PUT
// pair each, Remote repositories only on write.

func remoteSettingPath(key, setting string) string {
	return "/repositories/" + url.PathEscape(key) + "/" + setting
}

// UpstreamMode is the body of GET/PUT /repositories/{key}/upstream-mode.
type UpstreamMode struct {
	UpstreamMode string `json:"upstream_mode"`
	// cache_only whenever PROXY_UPSTREAM_MODE=cache_only forces it.
	EffectiveUpstreamMode string `json:"effective_upstream_mode,omitempty"`
}

func (c *Client) GetUpstreamMode(ctx context.Context, key string) (*UpstreamMode, error) {
	var out UpstreamMode
	if err := c.do(ctx, http.MethodGet, remoteSettingPath(key, "upstream-mode"), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SetUpstreamMode(ctx context.Context, key, mode string) (*UpstreamMode, error) {
	var out UpstreamMode
	if err := c.do(ctx, http.MethodPut, remoteSettingPath(key, "upstream-mode"), UpstreamMode{UpstreamMode: mode}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// OnUpstreamNotFound is the body of GET/PUT
// /repositories/{key}/on-upstream-not-found: `delete` (default) or `keep`.
type OnUpstreamNotFound struct {
	OnUpstreamNotFound string `json:"on_upstream_not_found"`
}

func (c *Client) GetOnUpstreamNotFound(ctx context.Context, key string) (*OnUpstreamNotFound, error) {
	var out OnUpstreamNotFound
	if err := c.do(ctx, http.MethodGet, remoteSettingPath(key, "on-upstream-not-found"), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SetOnUpstreamNotFound(ctx context.Context, key, policy string) (*OnUpstreamNotFound, error) {
	var out OnUpstreamNotFound
	if err := c.do(ctx, http.MethodPut, remoteSettingPath(key, "on-upstream-not-found"), OnUpstreamNotFound{OnUpstreamNotFound: policy}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// StaleIfErrorGrace is the GET/PUT /repositories/{key}/stale-if-error-grace
// response. OverrideSeconds is nil when the instance default applies.
type StaleIfErrorGrace struct {
	StaleIfErrorGraceSeconds int64  `json:"stale_if_error_grace_seconds"`
	OverrideSeconds          *int64 `json:"override_seconds"`
}

type setStaleIfErrorGraceRequest struct {
	StaleIfErrorGraceSeconds int64 `json:"stale_if_error_grace_seconds"`
}

func (c *Client) GetStaleIfErrorGrace(ctx context.Context, key string) (*StaleIfErrorGrace, error) {
	var out StaleIfErrorGrace
	if err := c.do(ctx, http.MethodGet, remoteSettingPath(key, "stale-if-error-grace"), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SetStaleIfErrorGrace(ctx context.Context, key string, seconds int64) (*StaleIfErrorGrace, error) {
	var out StaleIfErrorGrace
	if err := c.do(ctx, http.MethodPut, remoteSettingPath(key, "stale-if-error-grace"), setStaleIfErrorGraceRequest{StaleIfErrorGraceSeconds: seconds}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ProxyCacheCap is the GET/PUT/DELETE /repositories/{key}/proxy-cache-cap
// response. CapBytes is nil when no cap is set.
type ProxyCacheCap struct {
	CapBytes *int64 `json:"cap_bytes"`
}

type setProxyCacheCapRequest struct {
	CapBytes int64 `json:"cap_bytes"`
}

func (c *Client) GetProxyCacheCap(ctx context.Context, key string) (*ProxyCacheCap, error) {
	var out ProxyCacheCap
	if err := c.do(ctx, http.MethodGet, remoteSettingPath(key, "proxy-cache-cap"), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SetProxyCacheCap(ctx context.Context, key string, capBytes int64) (*ProxyCacheCap, error) {
	var out ProxyCacheCap
	if err := c.do(ctx, http.MethodPut, remoteSettingPath(key, "proxy-cache-cap"), setProxyCacheCapRequest{CapBytes: capBytes}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteProxyCacheCap(ctx context.Context, key string) error {
	return c.do(ctx, http.MethodDelete, remoteSettingPath(key, "proxy-cache-cap"), nil, nil)
}

// UncatalogedPolicy is set with PUT /repositories/{key}/security/uncataloged-policy
// and read back from GET /repositories/{key}/security: `fail` (default) or `warn`.
type UncatalogedPolicy struct {
	UncatalogedPolicy string `json:"uncataloged_policy"`
}

func (c *Client) GetUncatalogedPolicy(ctx context.Context, key string) (string, error) {
	var out UncatalogedPolicy
	if err := c.do(ctx, http.MethodGet, remoteSettingPath(key, "security"), nil, &out); err != nil {
		return "", err
	}
	return out.UncatalogedPolicy, nil
}

func (c *Client) SetUncatalogedPolicy(ctx context.Context, key, policy string) error {
	return c.do(ctx, http.MethodPut, remoteSettingPath(key, "security/uncataloged-policy"), UncatalogedPolicy{UncatalogedPolicy: policy}, nil)
}

// UpstreamLimits is the body of GET/PUT /repositories/{key}/upstream-limits
// (AK 1.13). A PUT replaces both, nil (or 0) is no limit.
type UpstreamLimits struct {
	MaxObjectBytes *int64 `json:"max_object_bytes"`
	BytesPerDay    *int64 `json:"bytes_per_day"`
}

func (c *Client) GetUpstreamLimits(ctx context.Context, key string) (*UpstreamLimits, error) {
	var out UpstreamLimits
	if err := c.do(ctx, http.MethodGet, remoteSettingPath(key, "upstream-limits"), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SetUpstreamLimits(ctx context.Context, key string, limits UpstreamLimits) (*UpstreamLimits, error) {
	var out UpstreamLimits
	if err := c.do(ctx, http.MethodPut, remoteSettingPath(key, "upstream-limits"), limits, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// OsRelease is the body of GET/PUT /repositories/{key}/security/os-release
// (AK 1.13.3): the distribution release a hosted Debian, RPM or Alpine
// repository's packages are graded on, nil clears it
type OsRelease struct {
	OsRelease *string `json:"os_release"`
}

func (c *Client) GetOsRelease(ctx context.Context, key string) (*OsRelease, error) {
	var out OsRelease
	if err := c.do(ctx, http.MethodGet, remoteSettingPath(key, "security/os-release"), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SetOsRelease(ctx context.Context, key string, release *string) (*OsRelease, error) {
	var out OsRelease
	if err := c.do(ctx, http.MethodPut, remoteSettingPath(key, "security/os-release"), OsRelease{OsRelease: release}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
