package unifi

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Exercise both SDK write paths. A model-only test can pass even when the
// network encoder drops the local selector before sending the HTTP request.
func TestSiteToSiteVPNCustomSelectorsLifecycle(t *testing.T) {
	h := newUpdateHarness(t, "unifi_site_to_site_vpn", "networkconf", "6650cc00000000000000c001", "{}",
		func(c *Client) harnessResource { return &siteToSiteVPNResource{client: c} })

	const remote = "198.51.100.0/24"
	cfg := map[string]attr.Value{
		"name":               types.StringValue("test-office"),
		"peer_ip":            types.StringValue("203.0.113.2"),
		"key_exchange":       types.StringValue("ikev1"),
		"pre_shared_key":     types.StringValue("test-only-shared-key"),
		"local_subnets_mode": types.StringValue("custom"),
		"local_subnets":      strList(t, "192.0.2.0/24"),
		"remote_subnets":     strList(t, remote),
	}
	config := h.config(cfg)
	planned := planResourceChange(t, h.typeName, h.schema, h.state.Raw, config, config)
	created := &resource.CreateResponse{State: h.state, Identity: h.identity}
	h.r.Create(h.ctx, resource.CreateRequest{
		Config: tfsdk.Config{Schema: h.schema, Raw: config},
		Plan:   tfsdk.Plan{Schema: h.schema, Raw: planned},
	}, created)
	if created.Diagnostics.HasError() {
		t.Fatalf("Create: %v", created.Diagnostics)
	}
	h.state, h.identity = created.State, created.Identity

	assertSelectors := func(operation string, field func(string) any, local string) {
		t.Helper()
		for key, want := range map[string]any{
			"local_vpn_subnets_mode": "custom",
			"local_vpn_subnets":      []any{local},
			"remote_vpn_subnets":     []any{remote},
		} {
			if got := field(key); !reflect.DeepEqual(got, want) {
				t.Errorf("%s %s = %#v, want %#v", operation, key, got, want)
			}
		}
	}
	assertSelectors("POST", h.fake.stored, "192.0.2.0/24")
	h.state = h.read()
	h.assertEqual("plan after creating and refreshing tunnel", h.state.Raw, h.plan(config))

	cfg["local_subnets"] = strList(t, "192.0.2.0/25")
	writes := h.apply(h.config(cfg))
	if len(writes) != 1 {
		t.Fatalf("Update sent %d PUT requests, want 1", len(writes))
	}
	assertSelectors("PUT", func(key string) any { return writes[0][key] }, "192.0.2.0/25")
}
