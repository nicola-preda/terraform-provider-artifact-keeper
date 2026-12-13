package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

// mcpAttr describes one MCP registry setting (#5253): flat on the repository
// object, valid for format `mcp` only.
type mcpAttr struct {
	name  string
	kind  string // string, bool, list, map
	desc  string
	oneOf []string
}

var mcpAttrs = []mcpAttr{
	{"mcp_package_policy", "string", "Which repositories a server version's packages may come from: `own-repos` (default, the ones in `mcp_package_repos`) or `open`.", []string{"own-repos", "open"}},
	{"mcp_package_repos", "map", "Backing repository key per package registry type (`npm`, `pypi`, `nuget`, `cargo`, `oci`, `mcpb`). Each must exist, match the type and be readable by the caller.", nil},
	{"mcp_namespace_allow", "list", "Namespace prefixes (letters, digits, `.` and `-`) servers may be published under.", nil},
	{"mcp_server_deny", "list", "Globs over the full server name (`com.evil/*`) refused on publish and hidden on serve. Deny wins over an approval.", nil},
	{"mcp_remote_posture", "string", "Remote only: `approval_required` (default) or `allow_with_gates`.", []string{"approval_required", "allow_with_gates"}},
	{"mcp_remote_posture_locked", "bool", "Remote only: an instance administrator's lock on `mcp_remote_posture` and `mcp_auto_approve_namespaces`. Instance administrators only.", nil},
	{"mcp_auto_approve_namespaces", "list", "Remote only: globs over the full server name approved on sync (`com.acme/*`). A bare namespace matches nothing and is refused.", nil},
	{"mcp_oci_floating_tag_policy", "string", "Remote only: `pin` (default) or `hide`.", []string{"pin", "hide"}},
	{"mcp_probe_remotes", "string", "Hosted and Remote: `off` (default), `hosted_only` or `all`.", []string{"off", "hosted_only", "all"}},
	{"mcp_probe_remotes_locked", "bool", "An instance administrator's lock on `mcp_probe_remotes` and `mcp_sandbox_introspection`. Instance administrators only.", nil},
	{"mcp_require_oci_label", "bool", "Refuse an OCI package whose image lacks a matching `io.modelcontextprotocol.server.name` label (default `false`: warn).", nil},
	{"mcp_require_namespace_grant", "bool", "Hosted and Remote: publishing needs a namespace-conditioned grant, not only repository write.", nil},
	{"mcp_remote_mode", "string", "Remote only: `allowlist` (default) or `mirror`.", []string{"allowlist", "mirror"}},
	{"mcp_sandbox_introspection", "string", "Hosted and Remote: `off` (default) or `on` (queue sandboxed stdio introspection runs).", []string{"off", "on"}},
	{"mcp_require_bundle_signature", "bool", "Hosted and Remote: refuse MCPB bundle uploads whose signature does not verify.", nil},
	{"mcp_remote_sync_paused", "bool", "Remote only: the scheduled sync skips this repository. Set it on create to configure the Remote before its first sync.", nil},
}

const mcpDescSuffix = " MCP repositories only (Artifact Keeper 1.12). Server-defaulted, dropping it from the config keeps the stored value."

func mcpResourceAttributes() map[string]schema.Attribute {
	out := map[string]schema.Attribute{}
	for _, a := range mcpAttrs {
		d := a.desc + mcpDescSuffix
		switch a.kind {
		case "string":
			var v []validator.String
			if a.oneOf != nil {
				v = []validator.String{stringvalidator.OneOf(a.oneOf...)}
			}
			out[a.name] = schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: d, Validators: v,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}}
		case "bool":
			out[a.name] = schema.BoolAttribute{Optional: true, Computed: true, MarkdownDescription: d,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}}
		case "list":
			out[a.name] = schema.ListAttribute{ElementType: types.StringType, Optional: true, Computed: true, MarkdownDescription: d,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()}}
		case "map":
			out[a.name] = schema.MapAttribute{ElementType: types.StringType, Optional: true, Computed: true, MarkdownDescription: d,
				PlanModifiers: []planmodifier.Map{mapplanmodifier.UseStateForUnknown()}}
		}
	}
	return out
}

func mcpDataSourceAttributes() map[string]dschema.Attribute {
	out := map[string]dschema.Attribute{}
	for _, a := range mcpAttrs {
		switch a.kind {
		case "string":
			out[a.name] = dschema.StringAttribute{Computed: true, MarkdownDescription: a.desc}
		case "bool":
			out[a.name] = dschema.BoolAttribute{Computed: true, MarkdownDescription: a.desc}
		case "list":
			out[a.name] = dschema.ListAttribute{ElementType: types.StringType, Computed: true, MarkdownDescription: a.desc}
		case "map":
			out[a.name] = dschema.MapAttribute{ElementType: types.StringType, Computed: true, MarkdownDescription: a.desc}
		}
	}
	return out
}

func optionalStringList(ctx context.Context, l types.List, diags *diag.Diagnostics) *[]string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	out := []string{}
	diags.Append(l.ElementsAs(ctx, &out, false)...)
	return &out
}

func optionalStringSet(ctx context.Context, set types.Set, diags *diag.Diagnostics) *[]string {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	out := []string{}
	diags.Append(set.ElementsAs(ctx, &out, false)...)
	return &out
}

func optionalStringMap(ctx context.Context, m types.Map, diags *diag.Diagnostics) *map[string]string {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}
	out := map[string]string{}
	diags.Append(m.ElementsAs(ctx, &out, false)...)
	return &out
}

// mcpSettingsFromModel sends only what the model holds. Pass the config so a
// value carried over from state is not resent (the locks need an instance
// administrator, and every field is refused on a non-MCP repository).
func mcpSettingsFromModel(ctx context.Context, m repositoryResourceModel) (client.McpSettings, diag.Diagnostics) {
	var diags diag.Diagnostics
	s := client.McpSettings{
		McpPackagePolicy:          optionalString(m.McpPackagePolicy),
		McpPackageRepos:           optionalStringMap(ctx, m.McpPackageRepos, &diags),
		McpNamespaceAllow:         optionalStringList(ctx, m.McpNamespaceAllow, &diags),
		McpServerDeny:             optionalStringList(ctx, m.McpServerDeny, &diags),
		McpRemotePosture:          optionalString(m.McpRemotePosture),
		McpRemotePostureLocked:    optionalBool(m.McpRemotePostureLocked),
		McpAutoApproveNamespaces:  optionalStringList(ctx, m.McpAutoApproveNamespaces, &diags),
		McpOciFloatingTagPolicy:   optionalString(m.McpOciFloatingTagPolicy),
		McpProbeRemotes:           optionalString(m.McpProbeRemotes),
		McpProbeRemotesLocked:     optionalBool(m.McpProbeRemotesLocked),
		McpRequireOciLabel:        optionalBool(m.McpRequireOciLabel),
		McpRequireNamespaceGrant:  optionalBool(m.McpRequireNamespaceGrant),
		McpRemoteMode:             optionalString(m.McpRemoteMode),
		McpSandboxIntrospection:   optionalString(m.McpSandboxIntrospection),
		McpRequireBundleSignature: optionalBool(m.McpRequireBundleSignature),
		McpRemoteSyncPaused:       optionalBool(m.McpRemoteSyncPaused),
	}
	return s, diags
}

func ptrStringList(ctx context.Context, p *[]string, diags *diag.Diagnostics) types.List {
	if p == nil {
		return types.ListNull(types.StringType)
	}
	v, d := types.ListValueFrom(ctx, types.StringType, *p)
	diags.Append(d...)
	return v
}

func ptrStringMap(ctx context.Context, p *map[string]string, diags *diag.Diagnostics) types.Map {
	if p == nil {
		return types.MapNull(types.StringType)
	}
	v, d := types.MapValueFrom(ctx, types.StringType, *p)
	diags.Append(d...)
	return v
}

func (m *repositoryResourceModel) setMcp(ctx context.Context, s client.McpSettings) diag.Diagnostics {
	var diags diag.Diagnostics
	m.McpPackagePolicy = stringPointerValue(s.McpPackagePolicy)
	m.McpPackageRepos = ptrStringMap(ctx, s.McpPackageRepos, &diags)
	m.McpNamespaceAllow = ptrStringList(ctx, s.McpNamespaceAllow, &diags)
	m.McpServerDeny = ptrStringList(ctx, s.McpServerDeny, &diags)
	m.McpRemotePosture = stringPointerValue(s.McpRemotePosture)
	m.McpRemotePostureLocked = boolPointerValue(s.McpRemotePostureLocked)
	m.McpAutoApproveNamespaces = ptrStringList(ctx, s.McpAutoApproveNamespaces, &diags)
	m.McpOciFloatingTagPolicy = stringPointerValue(s.McpOciFloatingTagPolicy)
	m.McpProbeRemotes = stringPointerValue(s.McpProbeRemotes)
	m.McpProbeRemotesLocked = boolPointerValue(s.McpProbeRemotesLocked)
	m.McpRequireOciLabel = boolPointerValue(s.McpRequireOciLabel)
	m.McpRequireNamespaceGrant = boolPointerValue(s.McpRequireNamespaceGrant)
	m.McpRemoteMode = stringPointerValue(s.McpRemoteMode)
	m.McpSandboxIntrospection = stringPointerValue(s.McpSandboxIntrospection)
	m.McpRequireBundleSignature = boolPointerValue(s.McpRequireBundleSignature)
	m.McpRemoteSyncPaused = boolPointerValue(s.McpRemoteSyncPaused)
	return diags
}

// keepEmptyMcp keeps a configured [] or {} the API reads back as absent.
func (m *repositoryResourceModel) keepEmptyMcp(prior repositoryResourceModel) {
	m.McpPackageRepos = keepEmptyMap(prior.McpPackageRepos, m.McpPackageRepos)
	m.McpNamespaceAllow = keepEmptyList(prior.McpNamespaceAllow, m.McpNamespaceAllow)
	m.McpServerDeny = keepEmptyList(prior.McpServerDeny, m.McpServerDeny)
	m.McpAutoApproveNamespaces = keepEmptyList(prior.McpAutoApproveNamespaces, m.McpAutoApproveNamespaces)
}
