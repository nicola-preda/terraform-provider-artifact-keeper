package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nicola-preda/terraform-provider-artifact-keeper/internal/client"
)

var _ datasource.DataSourceWithConfigure = (*peerDataSource)(nil)

func NewPeerDataSource() datasource.DataSource { return &peerDataSource{} }

type peerDataSource struct {
	client *client.Client
}

type peerDataSourceModel struct {
	Name           types.String `tfsdk:"name"`
	ID             types.String `tfsdk:"id"`
	EndpointURL    types.String `tfsdk:"endpoint_url"`
	Region         types.String `tfsdk:"region"`
	Status         types.String `tfsdk:"status"`
	CacheSizeBytes types.Int64  `tfsdk:"cache_size_bytes"`
	IsLocal        types.Bool   `tfsdk:"is_local"`
	CreatedAt      types.String `tfsdk:"created_at"`
}

func (d *peerDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_peer"
}

func (d *peerDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Looks up a registered peer instance by name, resolving the UUID (`id`) you pass to `peer_repository_subscription`, `peer_instance_label` and `peer_network_profile`.",
		Attributes: map[string]dschema.Attribute{
			"name":             dschema.StringAttribute{Required: true, MarkdownDescription: "Peer name, unique per instance."},
			"id":               dschema.StringAttribute{Computed: true, MarkdownDescription: "Peer UUID."},
			"endpoint_url":     dschema.StringAttribute{Computed: true},
			"region":           dschema.StringAttribute{Computed: true},
			"status":           dschema.StringAttribute{Computed: true, MarkdownDescription: "`online`, `offline`, `syncing` or `degraded`, as last reported."},
			"cache_size_bytes": dschema.Int64Attribute{Computed: true},
			"is_local":         dschema.BoolAttribute{Computed: true, MarkdownDescription: "Whether this entry is the instance itself."},
			"created_at":       dschema.StringAttribute{Computed: true},
		},
	}
}

func (d *peerDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (d *peerDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg peerDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	peers, err := d.client.ListPeers(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading peer", err.Error())
		return
	}
	p, err := findOne(peers, "peer", cfg.Name.ValueString(), func(p client.Peer) string { return p.Name })
	if err != nil {
		resp.Diagnostics.AddError("Error reading peer", err.Error())
		return
	}
	cfg.ID = types.StringValue(p.ID)
	cfg.EndpointURL = types.StringValue(p.EndpointURL)
	cfg.Region = stringPointerValue(p.Region)
	cfg.Status = types.StringValue(p.Status)
	cfg.CacheSizeBytes = types.Int64Value(p.CacheSizeBytes)
	cfg.IsLocal = types.BoolValue(p.IsLocal)
	cfg.CreatedAt = types.StringValue(p.CreatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}
