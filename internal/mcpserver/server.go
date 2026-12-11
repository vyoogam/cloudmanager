// Package mcpserver exposes CloudManager's configured cloud inventory to local
// AI clients over the MCP stdio transport.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/vyoogam/cloudmanager/internal/config"
	"github.com/vyoogam/cloudmanager/internal/core"
	"github.com/vyoogam/cloudmanager/internal/providers"
)

type ContextsInput struct{}

type ContextInfo struct {
	Name      string `json:"name" jsonschema:"configured CloudManager context name"`
	Provider  string `json:"provider" jsonschema:"cloud provider"`
	AccountID string `json:"account_id,omitempty" jsonschema:"account, project, or subscription id"`
	Account   string `json:"account_name,omitempty" jsonschema:"friendly account name"`
	Region    string `json:"region" jsonschema:"region covered by this context"`
	Current   bool   `json:"current" jsonschema:"whether this is the selected CloudManager context"`
}

type ContextsOutput struct {
	Contexts []ContextInfo `json:"contexts" jsonschema:"configured cloud contexts"`
}

type InventoryInput struct {
	Kind    string `json:"kind" jsonschema:"resource type: vms, disks, snapshots, firewalls, networks, subnets, clusters, databases, or storage"`
	Context string `json:"context,omitempty" jsonschema:"CloudManager context name; defaults to the configured current context"`
	Offset  int    `json:"offset,omitempty" jsonschema:"zero-based pagination offset"`
	Limit   int    `json:"limit,omitempty" jsonschema:"maximum resources to return; defaults to 100 and is capped at 500"`
}

type InventoryItem struct {
	Name    string `json:"name,omitempty" jsonschema:"resource name"`
	ID      string `json:"id,omitempty" jsonschema:"provider resource identifier"`
	State   string `json:"state,omitempty" jsonschema:"resource state when available"`
	Type    string `json:"type,omitempty" jsonschema:"resource type or size when available"`
	Details string `json:"details" jsonschema:"JSON encoded provider resource fields"`
}

type InventoryOutput struct {
	Context ContextInfo     `json:"context" jsonschema:"CloudManager context queried"`
	Kind    string          `json:"kind" jsonschema:"resource type queried"`
	Count   int             `json:"count" jsonschema:"total number of matching resources before pagination"`
	Offset  int             `json:"offset" jsonschema:"pagination offset used"`
	HasMore bool            `json:"has_more" jsonschema:"whether additional resources are available"`
	Items   []InventoryItem `json:"items" jsonschema:"resources found"`
}

func Run(cfg config.AppConfig, version string) error {
	server := mcp.NewServer(&mcp.Implementation{Name: "cloudmanager", Version: version}, nil)
	openWorld := true
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &openWorld}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "cloudmanager_list_contexts",
		Description: "List CloudManager cloud contexts configured on this machine. Does not return credentials.",
		Annotations: readOnly,
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ ContextsInput) (*mcp.CallToolResult, ContextsOutput, error) {
		contexts := make([]ContextInfo, 0)
		for _, cloudCtx := range config.ManagedContexts(cfg) {
			contexts = append(contexts, contextInfo(cloudCtx, cfg.CurrentContext))
		}
		return nil, ContextsOutput{Contexts: contexts}, nil
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:        "cloudmanager_list_resources",
		Description: "Read paginated resource inventory from one CloudManager context. Supported kinds: vms, disks, snapshots, firewalls, networks, subnets, clusters, databases, storage. Defaults to the selected context. This tool only reads cloud data.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input InventoryInput) (*mcp.CallToolResult, InventoryOutput, error) {
		return listResources(ctx, cfg, input)
	})
	return server.Run(context.Background(), &mcp.StdioTransport{})
}

func contextInfo(ctx core.CloudContext, current string) ContextInfo {
	return ContextInfo{
		Name: ctx.ContextName, Provider: ctx.Provider, AccountID: ctx.AccountID,
		Account: ctx.AccountName, Region: ctx.Region,
		Current: current != "" && strings.EqualFold(current, ctx.ContextName),
	}
}

func listResources(ctx context.Context, cfg config.AppConfig, input InventoryInput) (*mcp.CallToolResult, InventoryOutput, error) {
	kind := strings.ToLower(strings.TrimSpace(input.Kind))
	if kind == "" {
		return nil, InventoryOutput{}, fmt.Errorf("kind is required; choose vms, disks, snapshots, firewalls, networks, subnets, clusters, databases, or storage")
	}
	if input.Offset < 0 {
		return nil, InventoryOutput{}, fmt.Errorf("offset must be zero or greater")
	}
	limit := input.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	cloudCtx, ok := resolveContext(cfg, input.Context)
	if !ok {
		if strings.TrimSpace(input.Context) == "" {
			return nil, InventoryOutput{}, fmt.Errorf("no current context is configured; call cloudmanager_list_contexts and pass a context name")
		}
		return nil, InventoryOutput{}, fmt.Errorf("context %q is not configured; call cloudmanager_list_contexts for available names", input.Context)
	}
	provider := providers.GetProvider(cfg)
	var resources any
	var err error
	switch kind {
	case "vms", "vm":
		resources, err = provider.FetchVMs(ctx, cloudCtx)
	case "disks", "disk":
		p, ok := provider.(providers.DiskProvider)
		if !ok {
			return nil, InventoryOutput{}, unsupported(kind, cloudCtx, cfg.Backend)
		}
		resources, err = p.FetchDisks(ctx, cloudCtx)
	case "snapshots", "snapshot":
		p, ok := provider.(providers.SnapshotProvider)
		if !ok {
			return nil, InventoryOutput{}, unsupported(kind, cloudCtx, cfg.Backend)
		}
		resources, err = p.FetchSnapshots(ctx, cloudCtx)
	case "firewalls", "security-groups", "security_groups":
		p, ok := provider.(providers.FirewallProvider)
		if !ok {
			return nil, InventoryOutput{}, unsupported(kind, cloudCtx, cfg.Backend)
		}
		resources, err = p.FetchSecurityGroups(ctx, cloudCtx)
	case "networks", "network":
		p, ok := provider.(providers.NetworkProvider)
		if !ok {
			return nil, InventoryOutput{}, unsupported(kind, cloudCtx, cfg.Backend)
		}
		resources, err = p.FetchNetworks(ctx, cloudCtx)
	case "subnets", "subnet":
		p, ok := provider.(providers.NetworkProvider)
		if !ok {
			return nil, InventoryOutput{}, unsupported(kind, cloudCtx, cfg.Backend)
		}
		resources, err = p.FetchSubnets(ctx, cloudCtx)
	case "clusters", "cluster":
		p, ok := provider.(interface {
			FetchClusters(context.Context, core.CloudContext) ([]core.Cluster, error)
		})
		if !ok {
			return nil, InventoryOutput{}, unsupported(kind, cloudCtx, cfg.Backend)
		}
		resources, err = p.FetchClusters(ctx, cloudCtx)
	case "databases", "database":
		p, ok := provider.(interface {
			FetchDatabases(context.Context, core.CloudContext) ([]core.Database, error)
		})
		if !ok {
			return nil, InventoryOutput{}, unsupported(kind, cloudCtx, cfg.Backend)
		}
		resources, err = p.FetchDatabases(ctx, cloudCtx)
	case "storage", "buckets":
		p, ok := provider.(providers.StorageProvider)
		if !ok {
			return nil, InventoryOutput{}, unsupported(kind, cloudCtx, cfg.Backend)
		}
		resources, err = p.FetchStorageBuckets(ctx, cloudCtx)
	default:
		return nil, InventoryOutput{}, fmt.Errorf("unsupported kind %q; choose vms, disks, snapshots, firewalls, networks, subnets, clusters, databases, or storage", kind)
	}
	if err != nil {
		return nil, InventoryOutput{}, fmt.Errorf("list %s in context %q: %w", kind, cloudCtx.ContextName, err)
	}
	items, err := inventoryItems(resources)
	if err != nil {
		return nil, InventoryOutput{}, fmt.Errorf("encode %s inventory: %w", kind, err)
	}
	total := len(items)
	if input.Offset >= total {
		items = []InventoryItem{}
	} else {
		end := input.Offset + limit
		if end > total {
			end = total
		}
		items = items[input.Offset:end]
	}
	return nil, InventoryOutput{
		Context: contextInfo(cloudCtx, cfg.CurrentContext), Kind: kind,
		Count: total, Offset: input.Offset, HasMore: input.Offset+len(items) < total, Items: items,
	}, nil
}

func resolveContext(cfg config.AppConfig, name string) (core.CloudContext, bool) {
	contexts := config.ManagedContexts(cfg)
	if strings.TrimSpace(name) == "" {
		return config.CurrentCloudContext(cfg)
	}
	for _, ctx := range contexts {
		if strings.EqualFold(ctx.ContextName, strings.TrimSpace(name)) || strings.EqualFold(ctx.DisplayName(), strings.TrimSpace(name)) {
			return ctx, true
		}
	}
	return core.CloudContext{}, false
}

func unsupported(kind string, ctx core.CloudContext, backend string) error {
	return fmt.Errorf("%s inventory is not available for provider %s with backend %s", kind, ctx.Provider, backend)
}

func inventoryItems(resources any) ([]InventoryItem, error) {
	value := reflect.ValueOf(resources)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() != reflect.Slice && value.Kind() != reflect.Array {
		return nil, fmt.Errorf("provider returned %T, expected a resource list", resources)
	}
	items := make([]InventoryItem, 0, value.Len())
	for i := 0; i < value.Len(); i++ {
		resource := value.Index(i)
		if resource.Kind() == reflect.Pointer {
			resource = resource.Elem()
		}
		if resource.Kind() != reflect.Struct {
			continue
		}
		read := func(names ...string) string {
			for _, name := range names {
				field := resource.FieldByName(name)
				if field.IsValid() && field.Kind() == reflect.String {
					return field.String()
				}
			}
			return ""
		}
		details, err := json.Marshal(resource.Interface())
		if err != nil {
			return nil, err
		}
		items = append(items, InventoryItem{
			Name: read("Name", "DisplayName", "BucketName"), ID: read("ID", "Id", "ResourceID"),
			State: read("State", "Status", "Phase"), Type: read("Type", "MachineType", "Size"),
			Details: string(details),
		})
	}
	return items, nil
}
