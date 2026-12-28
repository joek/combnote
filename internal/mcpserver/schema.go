package mcpserver

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// object is a JSON object, here mostly a JSON schema.
type object = map[string]any

// recordType is a kind of record that tools can read, and in most cases also write.
type recordType struct {
	name     string // as in the changes feed and in photos
	plural   string // for tool names
	path     string // in the API
	schema   string // name in the API spec, without the suffix Input
	writable bool
	hint     string // what else the AI should know when creating records

	input   object // schema of the writable fields
	filters object // schemas of the list filters
}

var allTypes = []recordType{
	{name: "apiary", plural: "apiaries", path: "apiaries", schema: "Apiary", writable: true},
	{name: "hive", plural: "hives", path: "hives", schema: "Hive", writable: true,
		hint: "The apiary is given in `placements`. Create the apiaries first."},
	{name: "queen", plural: "queens", path: "queens", schema: "Queen", writable: true},
	{name: "inspection", plural: "inspections", path: "inspections", schema: "Inspection", writable: true},
	{name: "varroa_count", plural: "varroa_counts", path: "varroa-counts", schema: "VarroaCount", writable: true},
	{name: "treatment_product", plural: "treatment_products", path: "treatment-products", schema: "TreatmentProduct", writable: true},
	{name: "treatment", plural: "treatments", path: "treatments", schema: "Treatment", writable: true,
		hint: "Create the treatment products first. These records are a legal register: never guess doses, batches, suppliers or withdrawal periods."},
	{name: "feeding", plural: "feedings", path: "feedings", schema: "Feeding", writable: true},
	{name: "harvest", plural: "harvests", path: "harvests", schema: "Harvest", writable: true},
	{name: "task", plural: "tasks", path: "tasks", schema: "Task", writable: true},
	// Assigning a tag needs the tag itself, which only the app can scan.
	{name: "tag", plural: "tags", path: "tags", schema: "Tag"},
	{name: "photo", plural: "photos", path: "photos", schema: "Photo"},
}

// loadTypes adds the schemas from the API spec, so that new fields and filters of the
// API become available without a change here.
func loadTypes(spec *openapi3.T) ([]recordType, error) {
	types := slices.Clone(allTypes)
	for i := range types {
		t := &types[i]
		input := spec.Components.Schemas[t.schema+"Input"]
		item := spec.Paths.Value("/api/v1/tenants/{tenantId}/" + t.path)
		if input == nil || item == nil || item.GetOperation(http.MethodGet) == nil {
			return nil, fmt.Errorf("the API spec does not describe %s", t.plural)
		}
		var err error
		if t.input, err = flatten(input); err != nil {
			return nil, fmt.Errorf("%s: %w", t.schema, err)
		}
		t.filters = object{}
		for _, p := range item.GetOperation(http.MethodGet).Parameters {
			if p.Value.In != openapi3.ParameterInQuery {
				continue
			}
			filter, err := flatten(p.Value.Schema)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p.Value.Name, err)
			}
			filter["description"] = p.Value.Description
			t.filters[p.Value.Name] = filter
		}
	}
	return types, nil
}

// flatten converts a schema of the API to a JSON schema without references and
// combinations, because not all AI tools understand these.
func flatten(ref *openapi3.SchemaRef) (object, error) {
	s := ref.Value
	if len(s.OneOf) > 0 || len(s.AnyOf) > 0 || s.Not != nil {
		return nil, fmt.Errorf("schema %s uses a combination that is not supported", ref.Ref)
	}
	result, properties, required := object{}, object{}, []string{}
	for _, part := range s.AllOf {
		flat, err := flatten(part)
		if err != nil {
			return nil, err
		}
		if p, ok := flat["properties"].(object); ok {
			maps.Copy(properties, p)
		}
		if r, ok := flat["required"].([]string); ok {
			required = append(required, r...)
		}
		maps.Copy(result, flat)
	}
	own := *s
	own.AllOf, own.Properties, own.Required, own.Items, own.Example = nil, nil, nil, nil, nil
	data, err := json.Marshal(&own)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &result); err != nil { // keeps what the parts have set
		return nil, err
	}
	if format, _ := result["format"].(string); !slices.Contains([]string{"uuid", "date", "date-time"}, format) {
		delete(result, "format")
	}
	for name, property := range s.Properties {
		if properties[name], err = flatten(property); err != nil {
			return nil, err
		}
	}
	if len(properties) > 0 {
		result["type"], result["properties"] = "object", properties
	}
	if required = append(required, s.Required...); len(required) > 0 {
		result["required"] = required
	}
	if s.Items != nil {
		if result["items"], err = flatten(s.Items); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// unknownFields returns the JSON pointers of fields that the schema does not know. The
// API ignores them, but an AI must learn that such a value would be lost.
func unknownFields(schema object, value any, pointer string) []string {
	var unknown []string
	switch v := value.(type) {
	case object:
		properties, _ := schema["properties"].(object)
		for _, name := range slices.Sorted(maps.Keys(v)) {
			at := pointer + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
			if property, ok := properties[name].(object); ok {
				unknown = append(unknown, unknownFields(property, v[name], at)...)
			} else {
				unknown = append(unknown, at)
			}
		}
	case []any:
		items, _ := schema["items"].(object)
		for i, item := range v {
			unknown = append(unknown, unknownFields(items, item, fmt.Sprintf("%s/%d", pointer, i))...)
		}
	}
	return unknown
}
