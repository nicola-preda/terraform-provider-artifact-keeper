package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

// repoSetting is one per-repository value behind its own GET/PUT endpoint,
// keyed by repository key. A string value when oneOf is set, else an int64.
type repoSetting struct {
	typeName  string
	desc      string
	attr      string
	attrDesc  string
	oneOf     []string
	intMin    int64
	intMax    int64
	setErr    string
	get       func(ctx context.Context, c *client.Client, key string) (attr.Value, error)
	set       func(ctx context.Context, c *client.Client, key string, v attr.Value) error
	reset     func(ctx context.Context, c *client.Client, key string) error
	isInteger bool
}

type repoSettingResource struct {
	spec   repoSetting
	client *client.Client
}

var (
	_ resource.Resource                = (*repoSettingResource)(nil)
	_ resource.ResourceWithConfigure   = (*repoSettingResource)(nil)
	_ resource.ResourceWithImportState = (*repoSettingResource)(nil)
)

func (r *repoSettingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.spec.typeName
}

func (r *repoSettingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	var value schema.Attribute
	if r.spec.isInteger {
		value = schema.Int64Attribute{
			Required:            true,
			MarkdownDescription: r.spec.attrDesc,
			Validators:          []validator.Int64{int64validator.Between(r.spec.intMin, r.spec.intMax)},
		}
	} else {
		value = schema.StringAttribute{
			Required:            true,
			MarkdownDescription: r.spec.attrDesc,
			Validators:          []validator.String{stringvalidator.OneOf(r.spec.oneOf...)},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: r.spec.desc,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Equal to `repository_key`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"repository_key": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Key of the repository. Changing this forces a new resource.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			r.spec.attr: value,
		},
	}
}

func (r *repoSettingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *repoSettingResource) write(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics) {
	var key types.String
	diags.Append(plan.GetAttribute(ctx, path.Root("repository_key"), &key)...)
	var v attr.Value
	if r.spec.isInteger {
		var i types.Int64
		diags.Append(plan.GetAttribute(ctx, path.Root(r.spec.attr), &i)...)
		v = i
	} else {
		var s types.String
		diags.Append(plan.GetAttribute(ctx, path.Root(r.spec.attr), &s)...)
		v = s
	}
	if diags.HasError() {
		return
	}
	if err := r.spec.set(ctx, r.client, key.ValueString(), v); err != nil {
		diags.AddError(r.spec.setErr, err.Error())
		return
	}
	r.store(ctx, key.ValueString(), v, state, diags)
}

func (r *repoSettingResource) store(ctx context.Context, key string, v attr.Value, state *tfsdk.State, diags *diag.Diagnostics) {
	diags.Append(state.SetAttribute(ctx, path.Root("id"), key)...)
	diags.Append(state.SetAttribute(ctx, path.Root("repository_key"), key)...)
	diags.Append(state.SetAttribute(ctx, path.Root(r.spec.attr), v)...)
}

func (r *repoSettingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *repoSettingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *repoSettingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var key types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("repository_key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.spec.get(ctx, r.client, key.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading "+r.spec.typeName, err.Error())
		return
	}
	// Null means the override is gone, so the resource is too.
	if v.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}
	r.store(ctx, key.ValueString(), v, &resp.State, &resp.Diagnostics)
}

func (r *repoSettingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.spec.reset == nil {
		return
	}
	var key types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("repository_key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.spec.reset(ctx, r.client, key.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error resetting "+r.spec.typeName, err.Error())
	}
}

func (r *repoSettingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("repository_key"), req, resp)
}

func stringSetting(f func(ctx context.Context, c *client.Client, key, v string) error) func(context.Context, *client.Client, string, attr.Value) error {
	return func(ctx context.Context, c *client.Client, key string, v attr.Value) error {
		return f(ctx, c, key, v.(types.String).ValueString())
	}
}

func intSetting(f func(ctx context.Context, c *client.Client, key string, v int64) error) func(context.Context, *client.Client, string, attr.Value) error {
	return func(ctx context.Context, c *client.Client, key string, v attr.Value) error {
		return f(ctx, c, key, v.(types.Int64).ValueInt64())
	}
}

func NewRepositoryUpstreamModeResource() resource.Resource {
	return &repoSettingResource{spec: repoSetting{
		typeName: "repository_upstream_mode",
		desc:     "Whether a Remote repository may contact its upstream (Artifact Keeper 1.12). `cache_only` serves only what is cached and answers a miss with 404, the upstream is never contacted. `PROXY_UPSTREAM_MODE=cache_only` on the backend forces it instance-wide whatever is set here. Destroying the resource sets `online` again.",
		attr:     "upstream_mode",
		attrDesc: "`online` or `cache_only`.",
		oneOf:    []string{"online", "cache_only"},
		setErr:   "Error setting repository upstream mode",
		get: func(ctx context.Context, c *client.Client, key string) (attr.Value, error) {
			m, err := c.GetUpstreamMode(ctx, key)
			if err != nil {
				return nil, err
			}
			return types.StringValue(m.UpstreamMode), nil
		},
		set: stringSetting(func(ctx context.Context, c *client.Client, key, v string) error {
			_, err := c.SetUpstreamMode(ctx, key, v)
			return err
		}),
		reset: func(ctx context.Context, c *client.Client, key string) error {
			_, err := c.SetUpstreamMode(ctx, key, "online")
			return err
		},
	}}
}

func NewRepositoryOnUpstreamNotFoundResource() resource.Resource {
	return &repoSettingResource{spec: repoSetting{
		typeName: "repository_on_upstream_not_found",
		desc:     "What a Remote repository does when its upstream answers 404 or 410 for a path it has cached (Artifact Keeper 1.12). `delete` (the default) evicts the cached copy, `keep` keeps serving it, for a proxy used as a continuity copy of a registry whose content may disappear. Destroying the resource sets `delete` again.",
		attr:     "on_upstream_not_found",
		attrDesc: "`delete` or `keep`.",
		oneOf:    []string{"delete", "keep"},
		setErr:   "Error setting repository upstream-not-found policy",
		get: func(ctx context.Context, c *client.Client, key string) (attr.Value, error) {
			p, err := c.GetOnUpstreamNotFound(ctx, key)
			if err != nil {
				return nil, err
			}
			return types.StringValue(p.OnUpstreamNotFound), nil
		},
		set: stringSetting(func(ctx context.Context, c *client.Client, key, v string) error {
			_, err := c.SetOnUpstreamNotFound(ctx, key, v)
			return err
		}),
		reset: func(ctx context.Context, c *client.Client, key string) error {
			_, err := c.SetOnUpstreamNotFound(ctx, key, "delete")
			return err
		},
	}}
}

func NewRepositoryStaleIfErrorGraceResource() resource.Resource {
	return &repoSettingResource{spec: repoSetting{
		typeName:  "repository_stale_if_error_grace",
		desc:      "Per-repository RFC 5861 `stale-if-error` window for a Remote repository (Artifact Keeper 1.12): how long a cached body past its freshness TTL may still be served while the upstream is unreachable. Without an override the instance default applies (`PROXY_STALE_IF_ERROR_GRACE_SECS`, 3600). The API cannot remove an override, so destroying the resource leaves the last value in place.",
		attr:      "stale_if_error_grace_seconds",
		attrDesc:  "Grace window in seconds, `0` to `2592000` (30 days). `0` never serves a stale body.",
		isInteger: true,
		intMin:    0,
		intMax:    2592000,
		setErr:    "Error setting repository stale-if-error grace",
		get: func(ctx context.Context, c *client.Client, key string) (attr.Value, error) {
			g, err := c.GetStaleIfErrorGrace(ctx, key)
			if err != nil {
				return nil, err
			}
			return int64PointerValue(g.OverrideSeconds), nil
		},
		set: intSetting(func(ctx context.Context, c *client.Client, key string, v int64) error {
			_, err := c.SetStaleIfErrorGrace(ctx, key, v)
			return err
		}),
	}}
}

func NewRepositoryProxyCacheCapResource() resource.Resource {
	return &repoSettingResource{spec: repoSetting{
		typeName:  "repository_proxy_cache_cap",
		desc:      "Size cap on a Remote repository's proxy cache (Artifact Keeper 1.12). Setting it evicts least recently used entries down to the cap, and at the cap new fills are evicted for or refused. Repository administrator. Destroying the resource removes the cap.",
		attr:      "cap_bytes",
		attrDesc:  "Cap in bytes, positive.",
		isInteger: true,
		intMin:    1,
		intMax:    1<<63 - 1,
		setErr:    "Error setting repository proxy cache cap",
		get: func(ctx context.Context, c *client.Client, key string) (attr.Value, error) {
			p, err := c.GetProxyCacheCap(ctx, key)
			if err != nil {
				return nil, err
			}
			return int64PointerValue(p.CapBytes), nil
		},
		set: intSetting(func(ctx context.Context, c *client.Client, key string, v int64) error {
			_, err := c.SetProxyCacheCap(ctx, key, v)
			return err
		}),
		reset: func(ctx context.Context, c *client.Client, key string) error {
			return c.DeleteProxyCacheCap(ctx, key)
		},
	}}
}

func NewRepositoryUncatalogedPolicyResource() resource.Resource {
	return &repoSettingResource{spec: repoSetting{
		typeName: "repository_uncataloged_policy",
		desc:     "How a repository's security grade treats an artifact no scanner could catalog (Artifact Keeper 1.12). `fail` (the default) makes the repository `incomplete`, `warn` counts it as assessed, which relaxes every quality gate and promotion rule that fails closed on the grade status. Instance administrator. Destroying the resource sets `fail` again.",
		attr:     "uncataloged_policy",
		attrDesc: "`fail` or `warn`.",
		oneOf:    []string{"fail", "warn"},
		setErr:   "Error setting repository uncataloged policy",
		get: func(ctx context.Context, c *client.Client, key string) (attr.Value, error) {
			p, err := c.GetUncatalogedPolicy(ctx, key)
			if err != nil {
				return nil, err
			}
			return types.StringValue(p), nil
		},
		set: stringSetting(func(ctx context.Context, c *client.Client, key, v string) error {
			return c.SetUncatalogedPolicy(ctx, key, v)
		}),
		reset: func(ctx context.Context, c *client.Client, key string) error {
			return c.SetUncatalogedPolicy(ctx, key, "fail")
		},
	}}
}
