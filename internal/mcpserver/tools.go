package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxRecords   = 50 // per call of a create tool
	maxKeyLength = 200
	listLimit    = "50"
	maxPhotoSize = 4 << 20 // AI providers refuse larger images
)

func (s *server) tools(c *caller) []tool {
	tools := []tool{c.overviewTool(), s.listTool(c), s.getTool(c), c.evaluationTool(), c.photoTool()}
	if c.canWrite() {
		for _, t := range s.types {
			if t.writable {
				tools = append(tools, c.createTool(t))
			}
		}
		tools = append(tools, s.updateTool(c))
	}
	return tools
}

func input(required []string, properties object) object {
	schema := object{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func idSchema(description string) object {
	return object{"type": "string", "format": "uuid", "description": description}
}

// checkID makes sure that a value can be part of a path.
func checkID(name, id string) error {
	if _, err := uuid.Parse(id); err != nil || len(id) != 36 {
		return fmt.Errorf("%s must be the ID of a record, as returned by get_overview or list_records", name)
	}
	return nil
}

// typeSchema describes a parameter that selects one of the given types.
func typeSchema(types []recordType) object {
	names := []string{}
	for _, t := range types {
		names = append(names, t.name)
	}
	return object{"type": "string", "enum": names, "description": "Type of record."}
}

func findType(types []recordType, name string) (recordType, error) {
	i := slices.IndexFunc(types, func(t recordType) bool { return t.name == name })
	if i < 0 {
		return recordType{}, fmt.Errorf("unknown type %q; use one of %v", name, typeSchema(types)["enum"])
	}
	return types[i], nil
}

func (c *caller) overviewTool() tool {
	return tool{
		name: "get_overview", title: "Overview", input: input(nil, object{}),
		description: "Returns the beekeeping operation, your role, and all apiaries, hives and treatment products with their IDs. Call this first.",
		run: func(ctx context.Context, arguments json.RawMessage) (*mcp.CallToolResult, error) {
			if err := decode(arguments, &struct{}{}); err != nil {
				return nil, err
			}
			type apiary struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			type hive struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				Status   string `json:"status"`
				Kind     string `json:"kind,omitempty"`
				ApiaryID string `json:"apiaryId"`
			}
			type product struct {
				ID                    string `json:"id"`
				Name                  string `json:"name"`
				ActiveSubstance       string `json:"activeSubstance,omitempty"`
				DefaultWithdrawalDays int    `json:"defaultWithdrawalDays"`
				DefaultEffectDays     int    `json:"defaultEffectDays"`
			}
			apiaries, err := all[apiary](ctx, c, "apiaries")
			if err != nil {
				return nil, err
			}
			hives, err := all[hive](ctx, c, "hives")
			if err != nil {
				return nil, err
			}
			products, err := all[product](ctx, c, "treatment-products")
			if err != nil {
				return nil, err
			}
			return success(object{
				"operation": c.membership.Tenant.Name, "role": c.membership.Role, "canWrite": c.canWrite(),
				"apiaries": apiaries, "hives": hives, "treatmentProducts": products,
			})
		},
	}
}

func (s *server) listTool(c *caller) tool {
	// All filters in one schema, each with the types that support it.
	properties, supported := object{"type": typeSchema(s.types)}, map[string][]string{}
	for _, t := range s.types {
		for name, filter := range t.filters {
			properties[name] = maps.Clone(filter.(object))
			supported[name] = append(supported[name], t.name)
		}
	}
	for name, types := range supported {
		if len(types) < len(s.types) {
			filter := properties[name].(object)
			filter["description"] = fmt.Sprintf("%v Only for: %s.", filter["description"], strings.Join(types, ", "))
		}
	}
	properties["limit"].(object)["default"] = json.Number(listLimit)
	return tool{
		name: "list_records", title: "List records", input: input([]string{"type"}, properties),
		description: "Lists records of one type with all their fields. Dated records come newest first, tasks by due date. If the result contains nextCursor, there are more: call again with it as cursor and the same filters.",
		run: func(ctx context.Context, arguments json.RawMessage) (*mcp.CallToolResult, error) {
			var values object
			if err := decode(arguments, &values); err != nil {
				return nil, err
			}
			name, _ := values["type"].(string)
			t, err := findType(s.types, name)
			if err != nil {
				return nil, err
			}
			query := url.Values{"limit": {listLimit}}
			for key, value := range values {
				if key == "type" || value == nil {
					continue
				}
				if t.filters[key] == nil {
					return nil, fmt.Errorf("records of type %s cannot be filtered by %q; possible: %s", t.name, key, strings.Join(slices.Sorted(maps.Keys(t.filters)), ", "))
				}
				query.Set(key, fmt.Sprint(value))
			}
			page, err := c.get(ctx, query, t.path)
			if err != nil {
				return nil, err
			}
			return success(page)
		},
	}
}

func (s *server) getTool(c *caller) tool {
	return tool{
		name: "get_record", title: "Read a record", description: "Returns one record with all its fields.",
		input: input([]string{"type", "id"}, object{"type": typeSchema(s.types), "id": idSchema("ID of the record.")}),
		run: func(ctx context.Context, arguments json.RawMessage) (*mcp.CallToolResult, error) {
			var in struct{ Type, ID string }
			if err := decode(arguments, &in); err != nil {
				return nil, err
			}
			t, err := findType(s.types, in.Type)
			if err != nil {
				return nil, err
			}
			if err := checkID("id", in.ID); err != nil {
				return nil, err
			}
			record, err := c.get(ctx, nil, t.path, in.ID)
			if err != nil {
				return nil, err
			}
			return success(record)
		},
	}
}

func (c *caller) evaluationTool() tool {
	return tool{
		name: "get_treatment_evaluation", title: "Evaluate a treatment",
		description: "Returns the varroa counts of the hive before, during and after a treatment, to judge its effect. Only results with the same unit are comparable.",
		input:       input([]string{"treatmentId"}, object{"treatmentId": idSchema("ID of the treatment.")}),
		run: func(ctx context.Context, arguments json.RawMessage) (*mcp.CallToolResult, error) {
			var in struct{ TreatmentID string }
			if err := decode(arguments, &in); err != nil {
				return nil, err
			}
			if err := checkID("treatmentId", in.TreatmentID); err != nil {
				return nil, err
			}
			evaluation, err := c.get(ctx, nil, "treatments", in.TreatmentID, "evaluation")
			if err != nil {
				return nil, err
			}
			return success(evaluation)
		},
	}
}

func (c *caller) photoTool() tool {
	return tool{
		name: "get_photo", title: "View a photo",
		description: "Returns the image of a photo. Find photos with list_records and the type photo.",
		input: input([]string{"photoId"}, object{
			"photoId": idSchema("ID of the photo."),
			"size": object{"type": "string", "enum": []string{"thumbnail", "full"}, "default": "thumbnail",
				"description": "Use full only if details matter, because the image is much larger."},
		}),
		run: func(ctx context.Context, arguments json.RawMessage) (*mcp.CallToolResult, error) {
			var in struct{ PhotoID, Size string }
			if err := decode(arguments, &in); err != nil {
				return nil, err
			}
			if err := checkID("photoId", in.PhotoID); err != nil {
				return nil, err
			}
			if in.Size == "" {
				in.Size = "thumbnail"
			}
			r, err := c.call(ctx, http.MethodGet, c.tenantPath("photos", in.PhotoID, "content"), url.Values{"variant": {in.Size}}, nil, "")
			if err != nil {
				return nil, err
			}
			if !r.ok() {
				return nil, r.problem()
			}
			if r.body.Len() > maxPhotoSize {
				return nil, errors.New("the image is too large; use the size thumbnail")
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: r.body.Bytes(), MIMEType: r.header.Get("Content-Type")}}}, nil
		},
	}
}

// created is what a create tool reports about one record.
type created struct {
	ImportKey string `json:"importKey"`
	Status    string `json:"status"`
	ID        string `json:"id,omitempty"`
	Message   string `json:"message,omitempty"`
}

const (
	statusCreated   = "created"
	statusExists    = "exists"
	statusDifferent = "exists_with_other_content"
	statusError     = "error"
)

func (c *caller) createTool(t recordType) tool {
	record := maps.Clone(t.input)
	properties := maps.Clone(record["properties"].(object))
	properties["importKey"] = object{
		"type": "string", "minLength": 1, "maxLength": maxKeyLength,
		"description": "Unique name of this record that you choose, derived from the source, such as `oldapp-hive-12` or `card-7-2025-05-03`. Creating a record with the same key again does nothing.",
	}
	required, _ := record["required"].([]string)
	record["properties"], record["required"] = properties, append([]string{"importKey"}, required...)

	title := strings.ReplaceAll(t.plural, "_", " ")
	description := fmt.Sprintf("Creates up to %d %s. Each record is saved on its own, so some can fail while others are saved. The result contains the status and ID of each: `%s`, `%s` (nothing to do), `%s` (not changed; use update_record if the new content is right) or `%s`.",
		maxRecords, title, statusCreated, statusExists, statusDifferent, statusError)
	if t.hint != "" {
		description += " " + t.hint
	}
	return tool{
		name: "create_" + t.plural, title: "Create " + title, description: description, writes: true,
		input: input([]string{"records"}, object{"records": object{"type": "array", "minItems": 1, "maxItems": maxRecords, "items": record}}),
		run: func(ctx context.Context, arguments json.RawMessage) (*mcp.CallToolResult, error) {
			var in struct{ Records []object }
			if err := decode(arguments, &in); err != nil {
				return nil, err
			}
			if len(in.Records) == 0 || len(in.Records) > maxRecords {
				return nil, fmt.Errorf("send between 1 and %d records", maxRecords)
			}
			results, seen, failed := []created{}, map[string]bool{}, 0
			for _, record := range in.Records {
				key, _ := record["importKey"].(string)
				delete(record, "importKey")
				result := created{ImportKey: key}
				var err error
				switch {
				case strings.TrimSpace(key) == "" || utf8.RuneCountInString(key) > maxKeyLength:
					err = fmt.Errorf("importKey is required and may have up to %d characters", maxKeyLength)
				case seen[key]:
					err = errors.New("another record in this call has the same importKey")
				default:
					seen[key] = true
					result.Status, result.ID, err = c.create(ctx, t, key, record)
				}
				if err != nil {
					failed++
					result.Status, result.ID, result.Message = statusError, "", err.Error()
				}
				results = append(results, result)
			}
			result, err := success(object{"saved": len(results) - failed, "failed": failed, "results": results})
			if err == nil {
				result.IsError = failed == len(results)
			}
			return result, err
		},
	}
}

func (c *caller) create(ctx context.Context, t recordType, key string, record object) (status, id string, err error) {
	if err := checkFields(t, record); err != nil {
		return "", "", err
	}
	// The ID depends only on the key. The API returns the existing record if the ID is in use.
	id = uuid.NewSHA1(c.membership.Tenant.Id, []byte(t.name+"\x00"+key)).String()
	body := maps.Clone(record)
	body["id"] = id
	r, err := c.call(ctx, http.MethodPost, c.tenantPath(t.path), nil, body, "")
	if err != nil {
		return "", "", err
	}
	switch {
	case r.status == http.StatusCreated:
		return statusCreated, id, nil
	case !r.ok():
		err := r.problem()
		var refused *apiError
		if errors.As(err, &refused) && refused.Code == "id_deleted" {
			err = errors.New("a record with this importKey was deleted in the app; if the user wants it back, use a new importKey")
		}
		return "", "", err
	}
	// An update without the current version succeeds only if there is nothing to change. No
	// record has version 0, so this compares the contents and never changes anything.
	r, err = c.call(ctx, http.MethodPut, c.tenantPath(t.path, id), nil, record, `"0"`)
	switch {
	case err != nil:
		return "", "", err
	case r.ok():
		return statusExists, id, nil
	case r.status == http.StatusPreconditionFailed:
		return statusDifferent, id, nil
	}
	return "", "", r.problem()
}

func checkFields(t recordType, record object) error {
	if unknown := unknownFields(t.input, record, ""); len(unknown) > 0 {
		return fmt.Errorf("unknown fields: %s; put information without a matching field in notes", strings.Join(unknown, ", "))
	}
	return nil
}

func (s *server) updateTool(c *caller) tool {
	types := slices.DeleteFunc(slices.Clone(s.types), func(t recordType) bool { return !t.writable })
	return tool{
		name: "update_record", title: "Change a record", writes: true,
		description: "Changes the given fields of one record and keeps all others. Returns the changed record. The fields are those of the create tool for this type.",
		input: input([]string{"type", "id", "changes"}, object{
			"type": typeSchema(types), "id": idSchema("ID of the record."),
			"changes": object{"type": "object", "description": "Fields to change with their new values. null clears a field. Lists are replaced as a whole, so include the entries to keep, for example all placements of a hive."},
		}),
		run: func(ctx context.Context, arguments json.RawMessage) (*mcp.CallToolResult, error) {
			var in struct {
				Type, ID string
				Changes  object
			}
			if err := decode(arguments, &in); err != nil {
				return nil, err
			}
			t, err := findType(types, in.Type)
			if err != nil {
				return nil, err
			}
			if err := checkID("id", in.ID); err != nil {
				return nil, err
			}
			if len(in.Changes) == 0 {
				return nil, errors.New("changes must contain at least one field")
			}
			if err := checkFields(t, in.Changes); err != nil {
				return nil, err
			}
			path := c.tenantPath(t.path, in.ID)
			current, err := c.call(ctx, http.MethodGet, path, nil, nil, "")
			if err != nil {
				return nil, err
			}
			if !current.ok() {
				return nil, current.problem()
			}
			var record object
			d := json.NewDecoder(&current.body)
			d.UseNumber()
			if err := d.Decode(&record); err != nil {
				return nil, err
			}
			writable := t.input["properties"].(object)
			maps.DeleteFunc(record, func(name string, _ any) bool { return writable[name] == nil })
			// The version makes the API refuse the change if somebody else was faster.
			r, err := c.call(ctx, http.MethodPut, path, nil, merge(record, in.Changes), current.header.Get("ETag"))
			if err != nil {
				return nil, err
			}
			if !r.ok() {
				return nil, r.problem()
			}
			return success(json.RawMessage(r.body.Bytes()))
		},
	}
}

// merge applies changes to a JSON object as described in RFC 7396.
func merge(target, changes object) object {
	result := maps.Clone(target)
	if result == nil {
		result = object{}
	}
	for name, value := range changes {
		switch v := value.(type) {
		case nil:
			delete(result, name)
		case object:
			current, _ := result[name].(object)
			result[name] = merge(current, v)
		default:
			result[name] = v
		}
	}
	return result
}
