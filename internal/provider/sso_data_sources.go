package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ datasource.DataSourceWithConfigure = (*ssoOidcDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*ssoLdapDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*ssoSamlDataSource)(nil)
)

func NewSsoOidcDataSource() datasource.DataSource { return &ssoOidcDataSource{} }
func NewSsoLdapDataSource() datasource.DataSource { return &ssoLdapDataSource{} }
func NewSsoSamlDataSource() datasource.DataSource { return &ssoSamlDataSource{} }

type ssoOidcDataSource struct{ client *client.Client }
type ssoLdapDataSource struct{ client *client.Client }
type ssoSamlDataSource struct{ client *client.Client }

type ssoOidcDataSourceModel struct {
	Name      types.String `tfsdk:"name"`
	ID        types.String `tfsdk:"id"`
	IssuerURL types.String `tfsdk:"issuer_url"`
	ClientID  types.String `tfsdk:"client_id"`
	IsEnabled types.Bool   `tfsdk:"is_enabled"`
}

type ssoLdapDataSourceModel struct {
	Name       types.String `tfsdk:"name"`
	ID         types.String `tfsdk:"id"`
	ServerURL  types.String `tfsdk:"server_url"`
	UserBaseDN types.String `tfsdk:"user_base_dn"`
	IsEnabled  types.Bool   `tfsdk:"is_enabled"`
	Priority   types.Int64  `tfsdk:"priority"`
}

type ssoSamlDataSourceModel struct {
	Name       types.String `tfsdk:"name"`
	ID         types.String `tfsdk:"id"`
	Slug       types.String `tfsdk:"slug"`
	EntityID   types.String `tfsdk:"entity_id"`
	SsoURL     types.String `tfsdk:"sso_url"`
	SpEntityID types.String `tfsdk:"sp_entity_id"`
	IsEnabled  types.Bool   `tfsdk:"is_enabled"`
}

func ssoSchema(kind, use string, extra map[string]dschema.Attribute) dschema.Schema {
	attrs := map[string]dschema.Attribute{
		"name":       dschema.StringAttribute{Required: true, MarkdownDescription: kind + " provider name, unique per instance."},
		"id":         dschema.StringAttribute{Computed: true, MarkdownDescription: "Provider UUID."},
		"is_enabled": dschema.BoolAttribute{Computed: true},
	}
	for k, v := range extra {
		attrs[k] = v
	}
	return dschema.Schema{
		MarkdownDescription: "Looks up an existing " + kind + " provider by name" + use + ". Secrets are never read.",
		Attributes:          attrs,
	}
}

func (d *ssoOidcDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_oidc"
}

func (d *ssoOidcDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = ssoSchema("OIDC", ", resolving the UUID (`id`) you pass to `sso_oidc_group` and SSO-bound groups", map[string]dschema.Attribute{
		"issuer_url": dschema.StringAttribute{Computed: true},
		"client_id":  dschema.StringAttribute{Computed: true},
	})
}

func (d *ssoOidcDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *ssoOidcDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg ssoOidcDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	list, err := d.client.ListOidcConfigs(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading OIDC provider", err.Error())
		return
	}
	p, err := findOne(list, "OIDC provider", cfg.Name.ValueString(), func(p client.OidcConfig) string { return p.Name })
	if err != nil {
		resp.Diagnostics.AddError("Error reading OIDC provider", err.Error())
		return
	}
	cfg.ID = types.StringValue(p.ID)
	cfg.IssuerURL = types.StringValue(p.IssuerURL)
	cfg.ClientID = types.StringValue(p.ClientID)
	cfg.IsEnabled = types.BoolValue(p.IsEnabled)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}

func (d *ssoLdapDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_ldap"
}

func (d *ssoLdapDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = ssoSchema("LDAP", "", map[string]dschema.Attribute{
		"server_url":   dschema.StringAttribute{Computed: true},
		"user_base_dn": dschema.StringAttribute{Computed: true},
		"priority":     dschema.Int64Attribute{Computed: true},
	})
}

func (d *ssoLdapDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *ssoLdapDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg ssoLdapDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	list, err := d.client.ListLdapConfigs(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading LDAP provider", err.Error())
		return
	}
	p, err := findOne(list, "LDAP provider", cfg.Name.ValueString(), func(p client.LdapConfig) string { return p.Name })
	if err != nil {
		resp.Diagnostics.AddError("Error reading LDAP provider", err.Error())
		return
	}
	cfg.ID = types.StringValue(p.ID)
	cfg.ServerURL = types.StringValue(p.ServerURL)
	cfg.UserBaseDN = types.StringValue(p.UserBaseDN)
	cfg.IsEnabled = types.BoolValue(p.IsEnabled)
	cfg.Priority = types.Int64Value(p.Priority)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}

func (d *ssoSamlDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_saml"
}

func (d *ssoSamlDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = ssoSchema("SAML", "", map[string]dschema.Attribute{
		"slug":         dschema.StringAttribute{Computed: true},
		"entity_id":    dschema.StringAttribute{Computed: true, MarkdownDescription: "The IdP's entity ID."},
		"sso_url":      dschema.StringAttribute{Computed: true},
		"sp_entity_id": dschema.StringAttribute{Computed: true, MarkdownDescription: "Artifact Keeper's own entity ID, for the IdP side."},
	})
}

func (d *ssoSamlDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *ssoSamlDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg ssoSamlDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	list, err := d.client.ListSamlConfigs(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading SAML provider", err.Error())
		return
	}
	p, err := findOne(list, "SAML provider", cfg.Name.ValueString(), func(p client.SamlConfig) string { return p.Name })
	if err != nil {
		resp.Diagnostics.AddError("Error reading SAML provider", err.Error())
		return
	}
	cfg.ID = types.StringValue(p.ID)
	cfg.Slug = stringPointerValue(p.Slug)
	cfg.EntityID = types.StringValue(p.EntityID)
	cfg.SsoURL = types.StringValue(p.SsoURL)
	cfg.SpEntityID = types.StringValue(p.SpEntityID)
	cfg.IsEnabled = types.BoolValue(p.IsEnabled)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}
