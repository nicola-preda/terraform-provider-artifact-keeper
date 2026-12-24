package provider

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var (
	_ datasource.DataSourceWithConfigure = (*systemConfigDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*storageBackendsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*webhookJwksDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*configExportDataSource)(nil)
)

func NewSystemConfigDataSource() datasource.DataSource    { return &systemConfigDataSource{} }
func NewStorageBackendsDataSource() datasource.DataSource { return &storageBackendsDataSource{} }
func NewWebhookJwksDataSource() datasource.DataSource     { return &webhookJwksDataSource{} }
func NewConfigExportDataSource() datasource.DataSource    { return &configExportDataSource{} }

type systemConfigDataSource struct{ client *client.Client }
type storageBackendsDataSource struct{ client *client.Client }
type webhookJwksDataSource struct{ client *client.Client }
type configExportDataSource struct{ client *client.Client }

type systemConfigDataSourceModel struct {
	ID                     types.String `tfsdk:"id"`
	MaxUploadSizeBytes     types.Int64  `tfsdk:"max_upload_size_bytes"`
	DemoMode               types.Bool   `tfsdk:"demo_mode"`
	GuestAccessEnabled     types.Bool   `tfsdk:"guest_access_enabled"`
	OidcIssuer             types.String `tfsdk:"oidc_issuer"`
	SearchEngine           types.String `tfsdk:"search_engine"`
	StorageBackend         types.String `tfsdk:"storage_backend"`
	OidcEnabled            types.Bool   `tfsdk:"oidc_enabled"`
	LdapEnabled            types.Bool   `tfsdk:"ldap_enabled"`
	SsoEnabled             types.Bool   `tfsdk:"sso_enabled"`
	LocalLoginEnabled      types.Bool   `tfsdk:"local_login_enabled"`
	HiddenNavItems         types.List   `tfsdk:"hidden_nav_items"`
	TrivyEnabled           types.Bool   `tfsdk:"trivy_enabled"`
	OpenscapEnabled        types.Bool   `tfsdk:"openscap_enabled"`
	DependencyTrackEnabled types.Bool   `tfsdk:"dependency_track_enabled"`
	JSON                   types.String `tfsdk:"json"`
}

func (d *systemConfigDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_config"
}

func (d *systemConfigDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computedBool := func(desc string) dschema.Attribute {
		return dschema.BoolAttribute{Computed: true, MarkdownDescription: desc}
	}
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Reads the instance's public configuration (`GET /system/config`, the same document the web UI boots from): upload limit, storage backend, which sign-in methods and scanners are on. Use it to check feature flags at plan time. The scanner flags are null on servers that do not report them.",
		Attributes: map[string]dschema.Attribute{
			"id":                       dschema.StringAttribute{Computed: true, MarkdownDescription: "Always `system_config`."},
			"max_upload_size_bytes":    dschema.Int64Attribute{Computed: true, MarkdownDescription: "Largest accepted upload (`MAX_UPLOAD_SIZE`)."},
			"demo_mode":                computedBool(""),
			"guest_access_enabled":     computedBool("Whether anonymous reads are allowed."),
			"oidc_issuer":              dschema.StringAttribute{Computed: true},
			"search_engine":            dschema.StringAttribute{Computed: true},
			"storage_backend":          dschema.StringAttribute{Computed: true, MarkdownDescription: "Default storage backend of new repositories."},
			"oidc_enabled":             computedBool(""),
			"ldap_enabled":             computedBool(""),
			"sso_enabled":              computedBool(""),
			"local_login_enabled":      computedBool("Whether username and password sign-in is offered."),
			"hidden_nav_items":         dschema.ListAttribute{Computed: true, ElementType: types.StringType},
			"trivy_enabled":            computedBool(""),
			"openscap_enabled":         computedBool(""),
			"dependency_track_enabled": computedBool(""),
			"json":                     dschema.StringAttribute{Computed: true, MarkdownDescription: "The whole document as canonical JSON, for fields not flattened here (`jsondecode` it)."},
		},
	}
}

func (d *systemConfigDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *systemConfigDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	sc, err := d.client.GetSystemConfig(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading system config", err.Error())
		return
	}
	m, diags := systemConfigToModel(ctx, sc)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func systemConfigToModel(ctx context.Context, sc *client.SystemConfig) (systemConfigDataSourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	doc, err := canonicalJSON(string(sc.Raw))
	if err != nil {
		diags.AddError("Error decoding system config", err.Error())
		return systemConfigDataSourceModel{}, diags
	}
	hidden, d := stringListValue(ctx, append([]string{}, sc.UI.HiddenNavItems...))
	diags.Append(d...)
	m := systemConfigDataSourceModel{
		ID:                     types.StringValue("system_config"),
		MaxUploadSizeBytes:     types.Int64Value(sc.MaxUploadSizeBytes),
		DemoMode:               types.BoolValue(sc.DemoMode),
		GuestAccessEnabled:     types.BoolValue(sc.GuestAccessEnabled),
		OidcIssuer:             stringPointerValue(sc.OidcIssuer),
		SearchEngine:           stringPointerValue(sc.SearchEngine),
		StorageBackend:         stringPointerValue(sc.StorageBackend),
		OidcEnabled:            types.BoolValue(sc.Auth.OidcEnabled),
		LdapEnabled:            types.BoolValue(sc.Auth.LdapEnabled),
		SsoEnabled:             types.BoolValue(sc.Auth.SsoEnabled),
		LocalLoginEnabled:      types.BoolValue(sc.Auth.LocalLoginEnabled),
		HiddenNavItems:         hidden,
		TrivyEnabled:           types.BoolNull(),
		OpenscapEnabled:        types.BoolNull(),
		DependencyTrackEnabled: types.BoolNull(),
		JSON:                   types.StringValue(doc),
	}
	if s := sc.Scanners; s != nil {
		m.TrivyEnabled = types.BoolValue(s.TrivyEnabled)
		m.OpenscapEnabled = types.BoolValue(s.OpenscapEnabled)
		m.DependencyTrackEnabled = types.BoolValue(s.DependencyTrackEnabled)
	}
	return m, diags
}

type storageBackendsDataSourceModel struct {
	ID       types.String `tfsdk:"id"`
	Backends types.List   `tfsdk:"backends"`
}

func (d *storageBackendsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_storage_backends"
}

func (d *storageBackendsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Lists the storage backends this instance can store on (`filesystem` always, then `s3`, `azure`, `gcs` when configured on the server), the values `repository.storage_backend` accepts. Admin only.",
		Attributes: map[string]dschema.Attribute{
			"id":       dschema.StringAttribute{Computed: true, MarkdownDescription: "Always `storage_backends`."},
			"backends": dschema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Backend names, `filesystem` first."},
		},
	}
}

func (d *storageBackendsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *storageBackendsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	backends, err := d.client.ListStorageBackends(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading storage backends", err.Error())
		return
	}
	list, diags := stringListValue(ctx, append([]string{}, backends...))
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, storageBackendsDataSourceModel{ID: types.StringValue("storage_backends"), Backends: list})...)
}

type webhookJwksDataSourceModel struct {
	ID     types.String `tfsdk:"id"`
	JWKS   types.String `tfsdk:"jwks"`
	KeyIDs types.List   `tfsdk:"key_ids"`
}

func (d *webhookJwksDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook_jwks"
}

func (d *webhookJwksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Reads the JSON Web Key Set webhook receivers verify asymmetric (`v2=`) delivery signatures with. The set is empty when the server has no `AK_WEBHOOK_SECRET_KEY`.",
		Attributes: map[string]dschema.Attribute{
			"id":      dschema.StringAttribute{Computed: true, MarkdownDescription: "Always `webhook_jwks`."},
			"jwks":    dschema.StringAttribute{Computed: true, MarkdownDescription: "The key set as canonical JSON, `{\"keys\": [...]}`, ready to hand to a receiver."},
			"key_ids": dschema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "The `kid` of each key, as in `v2=<kid>:<sig>`."},
		},
	}
}

func (d *webhookJwksDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *webhookJwksDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	raw, err := d.client.GetWebhookJWKS(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading webhook JWKS", err.Error())
		return
	}
	doc, kids, err := decodeJWKS(raw)
	if err != nil {
		resp.Diagnostics.AddError("Error reading webhook JWKS", err.Error())
		return
	}
	list, diags := stringListValue(ctx, kids)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, webhookJwksDataSourceModel{ID: types.StringValue("webhook_jwks"), JWKS: types.StringValue(doc), KeyIDs: list})...)
}

func decodeJWKS(raw json.RawMessage) (string, []string, error) {
	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		return "", nil, err
	}
	doc, err := canonicalJSON(string(raw))
	if err != nil {
		return "", nil, err
	}
	kids := []string{}
	for _, k := range set.Keys {
		kids = append(kids, k.Kid)
	}
	return doc, kids, nil
}

type configExportDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	Repositories types.List   `tfsdk:"repositories"`
	Document     types.String `tfsdk:"document"`
}

func (d *configExportDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_config_export"
}

func (d *configExportDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Reads the config-as-code export (`GET /admin/config/export`, Artifact Keeper 1.13.0): repositories and their per-repository settings as one versioned JSON document, a read-only snapshot for drift reviews. Credentials are never included, each appears as a `secret_ref` placeholder. Import is deliberately not offered, it would compete with Terraform for the same objects. Admin only.",
		Attributes: map[string]dschema.Attribute{
			"id":           dschema.StringAttribute{Computed: true, MarkdownDescription: "Always `config_export`."},
			"repositories": dschema.ListAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: "Repository keys to export. Omit for every repository. An unknown key fails the read."},
			"document":     dschema.StringAttribute{Computed: true, MarkdownDescription: "The export document as canonical JSON (`jsondecode` it)."},
		},
	}
}

func (d *configExportDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *configExportDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg configExportDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	keys, diags := listToStringSlice(ctx, cfg.Repositories)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	raw, err := d.client.ExportConfig(ctx, keys)
	if err != nil {
		resp.Diagnostics.AddError("Error reading config export", err.Error())
		return
	}
	doc, err := canonicalJSON(string(raw))
	if err != nil {
		resp.Diagnostics.AddError("Error reading config export", err.Error())
		return
	}
	cfg.ID = types.StringValue("config_export")
	cfg.Document = types.StringValue(doc)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}
