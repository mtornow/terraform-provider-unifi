package unifi

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const staticWANTestDocument = `{
	"_id": "6650cc00000000000000a001", "purpose": "wan", "wan_networkgroup": "WAN",
	"name": "Internet", "wan_type": "static",
	"wan_ip": "192.0.2.2", "wan_netmask": "255.255.255.248", "wan_gateway": "192.0.2.1"
}`

func staticWANTestAddress(ip, mask, gateway string) types.Object {
	return types.ObjectValueMust(wanStaticModel{}.AttributeTypes(), map[string]attr.Value{
		"ip":      types.StringValue(ip),
		"netmask": types.StringValue(mask),
		"gateway": types.StringValue(gateway),
	})
}

func TestWANStaticCreate(t *testing.T) {
	h := newUpdateHarness(t, "unifi_wan", "networkconf", wanTestID, `{}`,
		func(c *Client) harnessResource { return &wanResource{client: c} })
	config := h.config(map[string]attr.Value{
		"name":   types.StringValue("Internet"),
		"type":   types.StringValue("static"),
		"static": staticWANTestAddress("192.0.2.2", "255.255.255.248", "192.0.2.1"),
	})
	planned := h.plan(config)
	resp := &fwresource.CreateResponse{
		State:    tfsdk.State{Schema: h.schema, Raw: planned.Copy()},
		Identity: &tfsdk.ResourceIdentity{Schema: h.identity.Schema, Raw: h.identity.Raw.Copy()},
	}
	h.r.Create(h.ctx, fwresource.CreateRequest{
		Config: tfsdk.Config{Schema: h.schema, Raw: config},
		Plan:   tfsdk.Plan{Schema: h.schema, Raw: planned},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Create: %v", resp.Diagnostics)
	}
	for key, value := range map[string]string{
		"wan_type":    "static",
		"wan_ip":      "192.0.2.2",
		"wan_netmask": "255.255.255.248",
		"wan_gateway": "192.0.2.1",
	} {
		if got := h.fake.stored(key); got != value {
			t.Errorf("stored %s = %v, want %s", key, got, value)
		}
	}
	h.state, h.identity = resp.State, resp.Identity
	h.assertEqual("plan after create", h.state.Raw, h.plan(config))
}

func TestWANStaticImportAndUpdate(t *testing.T) {
	h := newWANHarnessFrom(t, staticWANTestDocument)
	cfg := map[string]attr.Value{"name": types.StringValue("Internet")}
	var got types.Object
	if diags := h.state.GetAttribute(h.ctx, path.Root("static"), &got); diags.HasError() {
		t.Fatal(diags)
	}
	if !got.Equal(staticWANTestAddress("192.0.2.2", "255.255.255.248", "192.0.2.1")) {
		t.Fatalf("imported address = %s", got)
	}
	h.assertEqual("omitted static group after import", h.state.Raw, h.plan(h.config(cfg)))
	cfg["name"] = types.StringValue("Primary")
	assertBodies(t, h.apply(h.config(cfg)), `{"name":"Primary"}`)

	cfg["type"] = types.StringValue("static")
	cfg["static"] = staticWANTestAddress("192.0.2.2", "255.255.255.248", "192.0.2.3")
	assertBodies(t, h.apply(h.config(cfg)),
		`{"wan_ip":"192.0.2.2","wan_netmask":"255.255.255.248","wan_gateway":"192.0.2.3"}`)
	assertBodies(t, h.apply(h.config(cfg)))

	// Refresh captures an out-of-band gateway change. The declared address
	// restores the complete tuple on the next apply.
	h.fake.mu.Lock()
	h.fake.doc["wan_gateway"] = "192.0.2.4"
	h.fake.mu.Unlock()
	h.state = h.read()
	assertBodies(t, h.apply(h.config(cfg)),
		`{"wan_ip":"192.0.2.2","wan_netmask":"255.255.255.248","wan_gateway":"192.0.2.3"}`)

	cfg["type"] = types.StringValue("dhcp")
	delete(cfg, "static")
	assertBodies(t, h.apply(h.config(cfg)), `{"wan_type":"dhcp"}`)
	cfg["type"] = types.StringValue("static")
	cfg["static"] = staticWANTestAddress("198.51.100.2", "255.255.255.252", "198.51.100.1")
	assertBodies(t, h.apply(h.config(cfg)),
		`{"wan_type":"static","wan_ip":"198.51.100.2",`+
			`"wan_netmask":"255.255.255.252","wan_gateway":"198.51.100.1"}`)
}

func TestWANStaticAdoptionAndPartialState(t *testing.T) {
	// The controller has no saved gateway. Do not manufacture one in state
	// or send a blank value while adopting a WAN by network group.
	h := newWANHarnessFrom(t, `{
		"_id":"6650cc00000000000000a001","purpose":"wan","wan_networkgroup":"WAN",
		"name":"Legacy","wan_type":"static","wan_ip":"192.0.2.2","wan_netmask":"255.255.255.248"
	}`)
	var gateway types.String
	diags := h.state.GetAttribute(h.ctx, path.Root("static").AtName("gateway"), &gateway)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if !gateway.IsNull() {
		t.Fatalf("stored gateway = %s, want null", gateway)
	}
	r, ok := h.r.(*wanResource)
	if !ok {
		t.Fatalf("expected a WAN resource, got %T", h.r)
	}
	request, diags := r.modelToNetwork(h.ctx, &wanResourceModel{Name: types.StringValue("New name")})
	if diags.HasError() {
		t.Fatal(diags)
	}
	stored, err := r.adoptExistingWAN(h.ctx, "default", request)
	if err != nil {
		t.Fatal(err)
	}
	if stored.WANIP == nil || *stored.WANIP != "192.0.2.2" || stored.WANGateway != nil {
		t.Fatal("adoption changed stored static addressing")
	}
}

func TestWANStaticValidation(t *testing.T) {
	h := newWANHarnessFrom(t, staticWANTestDocument)
	static := types.StringValue("static")
	const ip, mask, gw = "192.0.2.2", "255.255.255.252", "192.0.2.1"
	valid := staticWANTestAddress(ip, mask, gw)
	unknown := types.ObjectUnknown(wanStaticModel{}.AttributeTypes())
	for _, tc := range []struct {
		name    string
		wanType types.String
		address types.Object
		invalid bool
	}{
		{"valid", static, valid, false},
		{"dhcp", types.StringValue("dhcp"), valid, true},
		{"no type", types.StringNull(), valid, true},
		{"unknown type", types.StringUnknown(), valid, false},
		{"disjoint mask", static, staticWANTestAddress(ip, "255.0.255.0", gw), true},
		{"IPv6 gateway", static, staticWANTestAddress(ip, mask, "::1"), true},
		{"IPv4-mapped IPv6", static, staticWANTestAddress("::ffff:192.0.2.2", mask, gw), true},
		{"unknown address", static, unknown, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := h.config(map[string]attr.Value{"type": tc.wanType, "static": tc.address})
			resp := &validator.ObjectResponse{}
			wanStaticValidator{}.ValidateObject(h.ctx, validator.ObjectRequest{
				Path:        path.Root("static"),
				ConfigValue: tc.address,
				Config:      tfsdk.Config{Schema: h.schema, Raw: config},
			}, resp)
			if resp.Diagnostics.HasError() != tc.invalid {
				t.Fatalf("validation diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}
