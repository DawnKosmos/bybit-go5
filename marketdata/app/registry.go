package app

import (
	"fmt"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// FieldSpec is the machine-readable core of a request schema (09 §4).
// WHY additionalProperties=false: unknown request fields must be rejected
// deterministically (03), not silently ignored by a struct decoder.
type FieldSpec struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"` // string|integer|boolean|object|array
	Required  bool     `json:"required"`
	Enum      []string `json:"enum,omitempty"`
	MinItems  int      `json:"minItems,omitempty"`
	MaxItems  int      `json:"maxItems,omitempty"`
	Min       int64    `json:"min,omitempty"`
	Max       int64    `json:"max,omitempty"`
	HasBounds bool     `json:"hasBounds,omitempty"`
	Comment   string   `json:"comment,omitempty"`
}

func reqStr(name string) FieldSpec { return FieldSpec{Name: name, Type: "string", Required: true} }
func optStr(name string) FieldSpec { return FieldSpec{Name: name, Type: "string"} }
func reqInt(name string) FieldSpec { return FieldSpec{Name: name, Type: "integer", Required: true} }
func optInt(name string) FieldSpec { return FieldSpec{Name: name, Type: "integer"} }
func reqObj(name string) FieldSpec { return FieldSpec{Name: name, Type: "object", Required: true} }
func optObj(name string) FieldSpec { return FieldSpec{Name: name, Type: "object"} }
func reqArr(name string) FieldSpec { return FieldSpec{Name: name, Type: "array", Required: true} }
func enumField(name string, vals ...string) FieldSpec {
	return FieldSpec{Name: name, Type: "string", Required: true, Enum: vals}
}

// Operation is one row of the normative registry (03 table + 09 §4).
// WHY Implemented=false in A1: unimplemented operations must answer
// UNAVAILABLE without side effects, never a silent stub success.
type Operation struct {
	ID          string      `json:"operationId"`
	Right       string      `json:"right"`
	Package     string      `json:"package"`
	Request     []FieldSpec `json:"requestFields"`
	Implemented bool        `json:"implemented"`
}

func (o Operation) FieldByName(name string) (FieldSpec, bool) {
	for _, f := range o.Request {
		if f.Name == name {
			return f, true
		}
	}
	return FieldSpec{}, false
}

// Registry is the single normative source for operation contracts (09 §1/§4).
type Registry struct {
	ops map[string]Operation
	// Order preserves a stable listing order for capabilities_list.
	Order []string
}

func NewRegistry(ops []Operation) *Registry {
	r := &Registry{ops: make(map[string]Operation, len(ops))}
	for _, o := range ops {
		r.ops[o.ID] = o
		r.Order = append(r.Order, o.ID)
	}
	return r
}

func (r *Registry) Get(id string) (Operation, bool) {
	o, ok := r.ops[id]
	return o, ok
}

func (r *Registry) All() []Operation {
	out := make([]Operation, 0, len(r.Order))
	for _, id := range r.Order {
		out = append(out, r.ops[id])
	}
	return out
}

// ValidateParams enforces required fields, declared types/enums/bounds and
// rejects unknown fields. params is the decoded JSON object (no free maps
// beyond transport decoding; values are checked against the schema here).
func (r *Registry) ValidateParams(op Operation, params map[string]any) error {
	if params == nil {
		params = map[string]any{}
	}
	for name := range params {
		if _, ok := op.FieldByName(name); !ok {
			return domain.InvalidInput(name, fmt.Sprintf("unknown field %q for operation %s", name, op.ID))
		}
	}
	for _, f := range op.Request {
		v, present := params[f.Name]
		if f.Required && !present {
			return domain.InvalidInput(f.Name, "required field missing: "+f.Name)
		}
		if !present || v == nil {
			continue
		}
		if err := checkFieldType(f, v); err != nil {
			return err
		}
	}
	return nil
}

func checkFieldType(f FieldSpec, v any) error {
	switch f.Type {
	case "string":
		s, ok := v.(string)
		if !ok {
			return domain.InvalidInput(f.Name, "must be a string")
		}
		if f.Enum != nil {
			for _, e := range f.Enum {
				if s == e {
					return nil
				}
			}
			return domain.InvalidInput(f.Name, "value not in allowed enum")
		}
	case "integer":
		n, ok := asInt64(v)
		if !ok {
			return domain.InvalidInput(f.Name, "must be an integer")
		}
		if f.HasBounds && (n < f.Min || n > f.Max) {
			return domain.InvalidInput(f.Name, "integer out of bounds")
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return domain.InvalidInput(f.Name, "must be a boolean")
		}
	case "object":
		if _, ok := v.(map[string]any); !ok {
			return domain.InvalidInput(f.Name, "must be an object")
		}
	case "array":
		arr, ok := v.([]any)
		if !ok {
			return domain.InvalidInput(f.Name, "must be an array")
		}
		if f.MinItems > 0 && len(arr) < f.MinItems {
			return domain.InvalidInput(f.Name, "array below minimum items")
		}
		if f.MaxItems > 0 && len(arr) > f.MaxItems {
			return domain.InvalidInput(f.Name, "array above maximum items")
		}
	default:
		return domain.InvalidInput(f.Name, "unknown schema type "+f.Type)
	}
	return nil
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		if n != float64(int64(n)) {
			return 0, false
		}
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}
