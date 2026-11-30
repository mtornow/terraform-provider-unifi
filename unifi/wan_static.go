package unifi

import (
	"context"
	"net"
	"net/netip"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

type wanStaticModel struct {
	IP      types.String `tfsdk:"ip"`
	Netmask types.String `tfsdk:"netmask"`
	Gateway types.String `tfsdk:"gateway"`
}

func (wanStaticModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"ip":      types.StringType,
		"netmask": types.StringType,
		"gateway": types.StringType,
	}
}

type wanStaticValidator struct{}

func (wanStaticValidator) Description(context.Context) string {
	return "Static IPv4 addressing requires type = static, IPv4 addresses, and a contiguous netmask."
}

func (v wanStaticValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (wanStaticValidator) ValidateObject(
	ctx context.Context,
	req validator.ObjectRequest,
	resp *validator.ObjectResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	var wanType types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("type"), &wanType)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !wanType.IsUnknown() && wanType.ValueString() != "static" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid WAN Type",
			"Set type to static when configuring the static IPv4 address.")
	}

	var address wanStaticModel
	resp.Diagnostics.Append(req.ConfigValue.As(ctx, &address, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		return
	}
	for _, field := range []struct {
		name  string
		value types.String
	}{
		{"ip", address.IP},
		{"netmask", address.Netmask},
		{"gateway", address.Gateway},
	} {
		if field.value.IsNull() || field.value.IsUnknown() {
			continue
		}
		ip, err := netip.ParseAddr(field.value.ValueString())
		if err != nil || !ip.Is4() {
			resp.Diagnostics.AddAttributeError(req.Path.AtName(field.name), "Invalid IPv4 Address",
				"Use a dotted-decimal IPv4 address.")
			continue
		}
		if field.name == "netmask" {
			if _, bits := net.IPMask(ip.AsSlice()).Size(); bits != 32 {
				resp.Diagnostics.AddAttributeError(req.Path.AtName(field.name), "Invalid IPv4 Netmask",
					"The subnet mask must have contiguous one bits followed by zero bits.")
			}
		}
	}
}
