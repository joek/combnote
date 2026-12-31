package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/joek/combnote/internal/api"
)

// aiTool is an MCP client with an API token.
type aiTool struct {
	t       *testing.T
	session *mcp.ClientSession
}

type withToken string

func (token withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(r)
}

func (c *client) newToken(tenant string, body M) string {
	c.e.t.Helper()
	var token api.ApiTokenCreated
	c.expect(http.StatusCreated, "POST", tenant+"/api-tokens", body, &token)
	return token.Secret
}

func (e *testEnv) aiTool(token string) *aiTool {
	e.t.Helper()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(e.t.Context(),
		&mcp.StreamableClientTransport{Endpoint: e.url + "/mcp", HTTPClient: &http.Client{Transport: withToken(token)}}, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { session.Close() })
	return &aiTool{e.t, session}
}

// call uses a tool and returns its text.
func (a *aiTool) call(name string, arguments M) (text string, failed bool) {
	a.t.Helper()
	result, err := a.session.CallTool(a.t.Context(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		a.t.Fatalf("%s: %v", name, err)
	}
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func (a *aiTool) succeeds(name string, arguments M, out any) {
	a.t.Helper()
	text, failed := a.call(name, arguments)
	if failed {
		a.t.Fatalf("%s: %s", name, text)
	}
	if err := json.Unmarshal([]byte(text), out); err != nil {
		a.t.Fatalf("%s: %v: %s", name, err, text)
	}
}

func (a *aiTool) fails(name string, arguments M, want string) {
	a.t.Helper()
	if text, failed := a.call(name, arguments); !failed || !strings.Contains(text, want) {
		a.t.Errorf("%s: got %q (failed: %t), want an error with %q", name, text, failed, want)
	}
}

type importResult struct {
	Saved, Failed int
	Results       []struct{ ImportKey, Status, ID, Message string }
}

func (a *aiTool) create(plural string, records ...M) importResult {
	a.t.Helper()
	var result importResult
	text, _ := a.call("create_"+plural, M{"records": records})
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		a.t.Fatalf("create_%s: %s", plural, text)
	}
	return result
}

func (r importResult) statuses() string {
	var all []string
	for _, x := range r.Results {
		all = append(all, x.Status)
	}
	return strings.Join(all, " ")
}

func (a *aiTool) toolNames() []string {
	a.t.Helper()
	list, err := a.session.ListTools(a.t.Context(), nil)
	if err != nil {
		a.t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestMCPNeedsToken(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	short := owner.newToken(tenant, M{"name": "Short", "role": "viewer", "expiresAt": time.Now().Add(time.Minute)})
	status := func(c *client, header ...string) int {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
		req, _ := http.NewRequest("POST", e.url+"/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Origin", e.url)
		for _, h := range header {
			req.Header.Set("Authorization", h)
		}
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		io.Copy(io.Discard, res.Body)
		if res.StatusCode == http.StatusUnauthorized && res.Header.Get("WWW-Authenticate") == "" {
			t.Error("the response does not say how to authenticate")
		}
		return res.StatusCode
	}
	if got := status(owner); got != http.StatusUnauthorized { // the session cookie does not count
		t.Errorf("session only: got %d", got)
	}
	if got := status(e.browser(), "Bearer cn_wrong"); got != http.StatusUnauthorized {
		t.Errorf("wrong token: got %d", got)
	}
	if got := status(e.browser(), "Bearer "+short); got != http.StatusOK {
		t.Errorf("valid token: got %d", got)
	}
	e.app.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if got := status(e.browser(), "Bearer "+short); got != http.StatusUnauthorized {
		t.Errorf("expired token: got %d", got)
	}

	e.app.config.MCP = false
	handler, err := e.app.Handler()
	if err != nil {
		t.Fatal(err)
	}
	e.handler = handler
	e.browser().fails(http.StatusNotFound, "not_found", "POST", "/mcp", M{})
}

func TestMCPRoles(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	other, otto := e.tenant("Other", "otto")
	foreign := otto.apiary(other, "Secret garden")
	own := owner.apiary(tenant, "Garden")

	viewer := e.aiTool(owner.newToken(tenant, M{"name": "Reader", "role": "viewer"}))
	want := []string{"get_overview", "get_photo", "get_record", "get_treatment_evaluation", "list_records"}
	if got := viewer.toolNames(); !slices.Equal(got, want) {
		t.Errorf("a viewer gets the tools %v", got)
	}
	if _, err := viewer.session.CallTool(t.Context(), &mcp.CallToolParams{Name: "create_apiaries", Arguments: M{"records": []M{{"importKey": "a", "name": "A"}}}}); err == nil {
		t.Error("a viewer can create records")
	}
	var overview struct {
		Operation, Role string
		CanWrite        bool
		Apiaries        []struct{ ID, Name string }
	}
	viewer.succeeds("get_overview", M{}, &overview)
	if overview.Operation != "Bees" || overview.Role != "viewer" || overview.CanWrite || len(overview.Apiaries) != 1 || overview.Apiaries[0].ID != own {
		t.Errorf("unexpected overview: %+v", overview)
	}

	editor := e.aiTool(owner.newToken(tenant, M{"name": "Import", "role": "editor"}))
	names := editor.toolNames()
	if len(names) != 16 || slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, "delete") }) {
		t.Errorf("an editor gets the tools %v", names)
	}
	editor.fails("get_record", M{"type": "apiary", "id": foreign}, "not_found")
	editor.fails("update_record", M{"type": "apiary", "id": foreign, "changes": M{"name": "Mine"}}, "not_found")
	editor.fails("get_record", M{"type": "apiary", "id": "../../" + strings.TrimPrefix(other, "/api/v1/tenants/")}, "must be the ID")
	editor.fails("get_record", M{"type": "member", "id": own}, "unknown type")
	editor.fails("update_record", M{"type": "tag", "id": own, "changes": M{"value": "x"}}, "unknown type")

	// The role is checked with every request.
	paul := e.member(tenant, owner, "paul", api.Owner)
	paul.expect(http.StatusOK, "PUT", tenant+"/members/"+owner.me().User.Id.String(), M{"role": "viewer"}, nil)
	if got := editor.toolNames(); !slices.Equal(got, want) {
		t.Errorf("after losing the role: %v", got)
	}
}

func TestMCPImport(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	ai := e.aiTool(owner.newToken(tenant, M{"name": "Import", "role": "editor"}))

	// AI tools get complete schemas.
	list, err := ai.session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		schema, _ := json.Marshal(tool.InputSchema)
		for _, bad := range []string{"$ref", "allOf", "readOnly", "int64"} {
			if strings.Contains(string(schema), bad) {
				t.Errorf("the schema of %s contains %s: %s", tool.Name, bad, schema)
			}
		}
		if tool.Name == "create_inspections" && !(strings.Contains(string(schema), `"foundationFramesAdded"`) && strings.Contains(string(schema), `"multipleOf":0.5`) && strings.Contains(string(schema), "How calmly")) {
			t.Errorf("incomplete schema: %s", schema)
		}
	}

	one := func(plural string, record M) string {
		t.Helper()
		record["importKey"] = "old-" + plural
		for _, want := range []string{"created", "exists"} { // repeating is safe
			if r := ai.create(plural, record); r.statuses() != want {
				t.Fatalf("%s: got %+v, want %s", plural, r, want)
			} else if want == "exists" {
				return r.Results[0].ID
			}
		}
		return ""
	}
	apiary := one("apiaries", M{"name": "Garden", "latitude": 50.25, "longitude": 8.5})
	product := one("treatment_products", M{"name": "Formic acid", "defaultWithdrawalDays": 0, "defaultEffectDays": 12})
	hive := one("hives", M{"name": "Hive 1", "status": "active", "placements": []M{{"apiaryId": apiary, "since": "2025-04-01T12:00:00+02:00"}}, "broodSetup": M{"initialLayers": 1, "initialFrames": 10}})
	queen := one("queens", M{"hiveId": hive, "year": 2024, "markColor": "green"})
	one("inspections", M{"hiveId": hive, "inspectedAt": "2025-05-01T12:00:00+02:00", "eggs": 2.5, "broodSection": M{"layersAdded": 1, "drawnFramesAdded": 10}})
	one("varroa_counts", M{"hiveId": hive, "method": "sugar_roll", "mites": 9, "bees": 300, "countedAt": "2025-07-01T12:00:00+02:00"})
	treatment := one("treatments", M{"hiveId": hive, "productId": product, "type": "single", "method": "evaporation", "effectDays": 12, "withdrawalDays": 0,
		"applications": []M{{"appliedAt": "2025-08-01T12:00:00+02:00", "amount": 200, "unit": "ml"}}})
	one("feedings", M{"hiveId": hive, "fedAt": "2025-09-01T12:00:00+02:00", "type": "syrup", "amount": 5.5, "unit": "l"})
	one("harvests", M{"hiveId": hive, "harvestedAt": "2025-06-01T12:00:00+02:00", "weightKg": 12.5})
	one("tasks", M{"title": "Buy jars", "dueOn": "2026-05-01"})

	var evaluation api.TreatmentEvaluation
	ai.succeeds("get_treatment_evaluation", M{"treatmentId": treatment}, &evaluation)
	if len(evaluation.Before) != 1 {
		t.Errorf("unexpected evaluation: %+v", evaluation)
	}

	// Errors concern single records and name the field.
	r := ai.create("harvests",
		M{"importKey": "h1", "hiveId": hive, "harvestedAt": "2025-06-02T12:00:00Z", "weightKg": 3},
		M{"importKey": "h2", "hiveId": hive, "harvestedAt": "2025-06-02T12:00:00Z", "weightKg": -3},
		M{"importKey": "h3", "hiveId": hive, "harvestedAt": "2025-06-02T12:00:00Z", "weightKg": 3, "colour": "gold"},
		M{"importKey": "h4", "hiveId": apiary, "harvestedAt": "2025-06-02T12:00:00Z", "weightKg": 3},
		M{"importKey": "h1", "hiveId": hive, "harvestedAt": "2025-06-03T12:00:00Z", "weightKg": 4},
		M{"hiveId": hive, "harvestedAt": "2025-06-02T12:00:00Z", "weightKg": 3},
		M{"importKey": "old-harvests", "hiveId": hive, "harvestedAt": "2025-06-01T10:00:00Z", "weightKg": 13},
	)
	if r.statuses() != "created error error error error error exists_with_other_content" || r.Saved != 2 || r.Failed != 5 {
		t.Errorf("unexpected result: %+v", r)
	}
	for i, want := range map[int]string{1: "/weightKg", 2: "/colour", 3: "/hiveId", 4: "same importKey", 5: "importKey is required"} {
		if !strings.Contains(r.Results[i].Message, want) {
			t.Errorf("record %d: got %q, want %q", i, r.Results[i].Message, want)
		}
	}
	var page struct {
		Items      []M
		NextCursor string
	}
	ai.succeeds("list_records", M{"type": "harvest", "hiveId": hive, "from": "2025-06-01T00:00:00Z"}, &page)
	if len(page.Items) != 2 || page.Items[1]["weightKg"] != 12.5 {
		t.Errorf("unexpected harvests: %+v", page.Items)
	}
	ai.succeeds("list_records", M{"type": "harvest", "limit": 1}, &page)
	if len(page.Items) != 1 || page.NextCursor == "" {
		t.Errorf("unexpected page: %+v", page)
	}
	ai.succeeds("list_records", M{"type": "task", "open": false}, &page)
	if len(page.Items) != 0 {
		t.Errorf("unexpected tasks: %+v", page)
	}
	ai.fails("list_records", M{"type": "apiary", "hiveId": hive}, "cannot be filtered")
	many := make([]M, 51)
	for i := range many {
		many[i] = M{"importKey": fmt.Sprint("t", i), "title": "x"}
	}
	ai.fails("create_tasks", M{"records": many}, "between 1 and 50")

	// A deleted record does not come back by itself.
	owner.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/queens/"+queen, nil, nil)
	if r := ai.create("queens", M{"importKey": "old-queens", "year": 2024}); !strings.Contains(r.Results[0].Message, "new importKey") {
		t.Errorf("unexpected result: %+v", r)
	}
}

func TestMCPUpdate(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	hive := owner.hive(tenant, "Hive 1", owner.apiary(tenant, "Garden"), M{"notes": "Old", "kind": "nucleus", "broodSetup": M{"initialLayers": 1, "initialFrames": 10}})
	id := hive.Id.String()
	ai := e.aiTool(owner.newToken(tenant, M{"name": "AI", "role": "editor"}))

	var changed api.Hive
	ai.succeeds("update_record", M{"type": "hive", "id": id, "changes": M{"name": "Hive 2", "notes": nil, "broodSetup": M{"initialLayers": 2}}}, &changed)
	if changed.Name != "Hive 2" || changed.Notes != nil || changed.Kind == nil || *changed.Kind != "nucleus" || len(changed.Placements) != 1 ||
		changed.BroodSetup.InitialLayers != 2 || changed.BroodSetup.InitialFrames != 10 || changed.Version != hive.Version+1 {
		t.Errorf("unexpected hive: %+v", changed)
	}
	ai.fails("update_record", M{"type": "hive", "id": id, "changes": M{"apiaryId": id}}, "/apiaryId")
	ai.fails("update_record", M{"type": "hive", "id": id, "changes": M{"status": "gone"}}, "/status")
	ai.fails("update_record", M{"type": "hive", "id": id, "changes": M{"name": nil}}, "/name")
	ai.fails("update_record", M{"type": "hive", "id": id, "changes": M{}}, "at least one")
	if got := owner.getHive(tenant, hive); got.Version != changed.Version {
		t.Errorf("a refused change was saved: %+v", got)
	}
}

func TestMCPPhoto(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	path := owner.photo(tenant, "apiary", owner.apiary(tenant, "Garden"))
	id := path[strings.LastIndex(path, "/")+1:]
	ai := e.aiTool(owner.newToken(tenant, M{"name": "AI", "role": "viewer"}))
	ai.fails("get_photo", M{"photoId": id}, "not_found") // not uploaded yet
	owner.upload(path, testImage(t, 90), http.StatusOK, "")
	for _, size := range []string{"", "thumbnail", "full"} {
		arguments := M{"photoId": id}
		if size != "" {
			arguments["size"] = size
		}
		result, err := ai.session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_photo", Arguments: arguments})
		if err != nil || result.IsError {
			t.Fatalf("%q: %v %+v", size, err, result)
		}
		if image := result.Content[0].(*mcp.ImageContent); image.MIMEType != "image/jpeg" || !strings.HasPrefix(string(image.Data), "\xff\xd8") {
			t.Errorf("%q: got %s", size, image.MIMEType)
		}
	}
	ai.fails("get_photo", M{"photoId": id, "size": "huge"}, "variant")
}

func TestMCPOnlyToken(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	apiary := tenant + "/apiaries/" + owner.apiary(tenant, "Garden")
	secret := owner.newToken(tenant, M{"name": "AI", "role": "editor", "access": "mcp"})
	owner.newToken(tenant, M{"name": "Scale", "role": "editor"})
	owner.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/api-tokens", M{"name": "x", "role": "editor", "access": "all"})
	var tokens []api.ApiToken
	owner.expect(http.StatusOK, "GET", tenant+"/api-tokens", nil, &tokens)
	if len(tokens) != 2 || tokens[0].Access != api.Mcp || tokens[1].Access != api.Api {
		t.Errorf("unexpected tokens: %+v", tokens)
	}

	stolen := e.script(secret)
	stolen.at("1").fails(http.StatusForbidden, "mcp_only", "DELETE", apiary, nil)
	stolen.fails(http.StatusForbidden, "mcp_only", "GET", apiary, nil)
	stolen.fails(http.StatusForbidden, "mcp_only", "GET", "/api/v1/me", nil)
	stolen.fails(http.StatusForbidden, "mcp_only", "GET", tenant+"/api-tokens", nil)

	ai := e.aiTool(secret)
	if r := ai.create("apiaries", M{"importKey": "a", "name": "Forest"}); r.statuses() != "created" {
		t.Errorf("unexpected result: %+v", r)
	}
}
