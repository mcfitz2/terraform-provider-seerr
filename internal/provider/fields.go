package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// kind is the Terraform type of a field.
type kind int

const (
	kString kind = iota
	kInt
	kBool
	kIntList
)

// field maps one Terraform attribute to one key of a Seerr settings object.
//
// A field is Required, ReadOnly (computed only), or optional. Optional fields
// are Optional+Computed: when the configuration leaves them out, the value
// already in Seerr is kept and recorded in state, so importing a live object
// gives an empty plan.
type field struct {
	Attr      string
	JSON      string
	Kind      kind
	Required  bool
	ReadOnly  bool
	Sensitive bool
	Desc      string
}

func buildAttributes(fields []field) map[string]schema.Attribute {
	out := map[string]schema.Attribute{}
	for _, f := range fields {
		optional := !f.Required && !f.ReadOnly
		computed := !f.Required
		switch f.Kind {
		case kString:
			a := schema.StringAttribute{Required: f.Required, Optional: optional, Computed: computed, Sensitive: f.Sensitive, Description: f.Desc}
			if computed {
				a.PlanModifiers = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
			}
			out[f.Attr] = a
		case kInt:
			a := schema.Int64Attribute{Required: f.Required, Optional: optional, Computed: computed, Sensitive: f.Sensitive, Description: f.Desc}
			if computed {
				a.PlanModifiers = []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}
			}
			out[f.Attr] = a
		case kBool:
			a := schema.BoolAttribute{Required: f.Required, Optional: optional, Computed: computed, Sensitive: f.Sensitive, Description: f.Desc}
			if computed {
				a.PlanModifiers = []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}
			}
			out[f.Attr] = a
		case kIntList:
			a := schema.ListAttribute{ElementType: types.Int64Type, Required: f.Required, Optional: optional, Computed: computed, Sensitive: f.Sensitive, Description: f.Desc}
			if computed {
				a.PlanModifiers = []planmodifier.List{listplanmodifier.UseStateForUnknown()}
			}
			out[f.Attr] = a
		}
	}
	return out
}

// attrGetter is satisfied by tfsdk.Plan, tfsdk.Config and tfsdk.State.
type attrGetter interface {
	GetAttribute(ctx context.Context, p path.Path, target interface{}) diag.Diagnostics
}

// attrSetter is satisfied by *tfsdk.State.
type attrSetter interface {
	SetAttribute(ctx context.Context, p path.Path, val interface{}) diag.Diagnostics
}

// planToJSON returns the JSON values of every writable field that is known and
// not null in the plan.
func planToJSON(ctx context.Context, src attrGetter, fields []field) (map[string]any, diag.Diagnostics) {
	var diags diag.Diagnostics
	out := map[string]any{}
	for _, f := range fields {
		if f.ReadOnly {
			continue
		}
		p := path.Root(f.Attr)
		switch f.Kind {
		case kString:
			var v types.String
			diags.Append(src.GetAttribute(ctx, p, &v)...)
			if !v.IsNull() && !v.IsUnknown() {
				out[f.JSON] = v.ValueString()
			}
		case kInt:
			var v types.Int64
			diags.Append(src.GetAttribute(ctx, p, &v)...)
			if !v.IsNull() && !v.IsUnknown() {
				out[f.JSON] = v.ValueInt64()
			}
		case kBool:
			var v types.Bool
			diags.Append(src.GetAttribute(ctx, p, &v)...)
			if !v.IsNull() && !v.IsUnknown() {
				out[f.JSON] = v.ValueBool()
			}
		case kIntList:
			var v types.List
			diags.Append(src.GetAttribute(ctx, p, &v)...)
			if !v.IsNull() && !v.IsUnknown() {
				var ints []int64
				diags.Append(v.ElementsAs(ctx, &ints, false)...)
				if ints == nil {
					ints = []int64{}
				}
				out[f.JSON] = ints
			}
		}
	}
	return out, diags
}

// jsonToState writes every field from obj into dst. Keys absent from obj
// become null.
func jsonToState(ctx context.Context, dst attrSetter, fields []field, obj map[string]any) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, f := range fields {
		p := path.Root(f.Attr)
		raw, present := lookup(obj, f.JSON)
		if !present || raw == nil {
			switch f.Kind {
			case kString:
				diags.Append(dst.SetAttribute(ctx, p, types.StringNull())...)
			case kInt:
				diags.Append(dst.SetAttribute(ctx, p, types.Int64Null())...)
			case kBool:
				diags.Append(dst.SetAttribute(ctx, p, types.BoolNull())...)
			case kIntList:
				diags.Append(dst.SetAttribute(ctx, p, types.ListNull(types.Int64Type))...)
			}
			continue
		}
		switch f.Kind {
		case kString:
			s, ok := raw.(string)
			if !ok {
				s = fmt.Sprint(raw)
			}
			diags.Append(dst.SetAttribute(ctx, p, types.StringValue(s))...)
		case kInt:
			n, err := toInt64(raw)
			if err != nil {
				diags.AddAttributeError(p, "Unexpected value from Seerr", err.Error())
				continue
			}
			diags.Append(dst.SetAttribute(ctx, p, types.Int64Value(n))...)
		case kBool:
			b, ok := raw.(bool)
			if !ok {
				diags.AddAttributeError(p, "Unexpected value from Seerr", fmt.Sprintf("%s: expected bool, got %T", f.JSON, raw))
				continue
			}
			diags.Append(dst.SetAttribute(ctx, p, types.BoolValue(b))...)
		case kIntList:
			items, ok := raw.([]any)
			if !ok {
				diags.AddAttributeError(p, "Unexpected value from Seerr", fmt.Sprintf("%s: expected list, got %T", f.JSON, raw))
				continue
			}
			elems := make([]attr.Value, 0, len(items))
			for _, it := range items {
				n, err := toInt64(it)
				if err != nil {
					diags.AddAttributeError(p, "Unexpected value from Seerr", err.Error())
					continue
				}
				elems = append(elems, types.Int64Value(n))
			}
			lv, d := types.ListValue(types.Int64Type, elems)
			diags.Append(d...)
			diags.Append(dst.SetAttribute(ctx, p, lv)...)
		}
	}
	return diags
}

func toInt64(v any) (int64, error) {
	switch n := v.(type) {
	case json.Number:
		return n.Int64()
	case float64:
		return int64(n), nil
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case string:
		return strconv.ParseInt(n, 10, 64)
	}
	return 0, fmt.Errorf("expected number, got %T", v)
}

// lookup reads a dotted key such as "options.accessToken" from obj.
func lookup(obj map[string]any, key string) (any, bool) {
	parts := strings.Split(key, ".")
	cur := obj
	for i, p := range parts {
		v, ok := cur[p]
		if !ok {
			return nil, false
		}
		if i == len(parts)-1 {
			return v, true
		}
		next, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		cur = next
	}
	return nil, false
}

// assign writes v at a dotted key in obj, creating objects on the way.
func assign(obj map[string]any, key string, v any) {
	parts := strings.Split(key, ".")
	cur := obj
	for _, p := range parts[:len(parts)-1] {
		next, ok := cur[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
	cur[parts[len(parts)-1]] = v
}
