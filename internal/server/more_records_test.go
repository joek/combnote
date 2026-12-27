package server

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/joek/combnote/internal/api"
)

func TestMoreRecordFields(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	hive := c.hive(tenant, "Z006", apiary, nil).Id.String()
	c.checkFields(tenant, "/tags", "tags", M{"type": "nfc", "value": "04A2B3", "hiveId": hive}, M{"type": "qr", "value": "https://example.com/x y"}, 0)
	c.checkFields(tenant, "/queens", "queens",
		M{
			"hiveId": hive, "year": 2026.0, "markColor": "white", "markNumber": "17", "studbookNumber": "DE-1", "origin": "Own",
			"introducedAt": "2026-05-01T10:00:00Z", "endedAt": "2026-09-01T10:00:00Z", "notes": "a",
		}, M{}, 0)
	c.checkFields(tenant, "/feedings", "feedings",
		M{"hiveId": hive, "fedAt": "2026-08-01T10:00:00Z", "type": "syrup", "amount": 2.5, "unit": "l", "notes": "a"},
		M{"hiveId": hive, "fedAt": "2026-08-02T10:00:00Z", "type": "fondant", "amount": 0.0, "unit": "kg"}, 0)
	c.checkFields(tenant, "/harvests", "harvests",
		M{"hiveId": hive, "harvestedAt": "2026-06-01T10:00:00Z", "weightKg": 12.3, "honeyType": "Spring", "waterContentPercent": 17.2, "notes": "a"},
		M{"hiveId": hive, "harvestedAt": "2026-06-02T10:00:00Z", "weightKg": 0.0}, 0)
	c.checkFields(tenant, "/tasks", "tasks",
		M{"title": "Add a layer", "hiveId": hive, "dueOn": "2026-05-01", "completedAt": "2026-05-02T10:00:00Z", "notes": "a"},
		M{"title": "Mow", "apiaryId": apiary}, 0)
}

func TestMoreRecordValidation(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	hive := c.hive(tenant, "Z006", apiary, nil).Id.String()
	other, otto := e.tenant("Other", "otto")
	foreignApiary := otto.apiary(other, "Y")
	foreign := otto.hive(other, "X", foreignApiary, nil).Id.String()
	const at = "2026-05-01T10:00:00Z"
	for _, test := range []struct {
		path, pointer string
		body          M
	}{
		{"/tags", "/value", M{"type": "nfc", "value": "04:A2"}},
		{"/tags", "/value", M{"type": "rfid", "value": "04a2"}},
		{"/tags", "/value", M{"type": "qr", "value": " "}},
		{"/tags", "/type", M{"type": "smell", "value": "1"}},
		{"/tags", "/hiveId", M{"type": "qr", "value": "1", "hiveId": foreign}},
		{"/queens", "/hiveId", M{"hiveId": foreign}},
		{"/queens", "/markColor", M{"markColor": "pink"}},
		{"/queens", "/endedAt", M{"introducedAt": at, "endedAt": "2026-04-01T10:00:00Z"}},
		{"/feedings", "/hiveId", M{"hiveId": foreign, "fedAt": at, "type": "syrup", "amount": 1, "unit": "l"}},
		{"/feedings", "/amount", M{"hiveId": hive, "fedAt": at, "type": "syrup", "amount": -1, "unit": "l"}},
		{"/harvests", "/hiveId", M{"hiveId": foreign, "harvestedAt": at, "weightKg": 1}},
		{"/harvests", "/waterContentPercent", M{"hiveId": hive, "harvestedAt": at, "weightKg": 1, "waterContentPercent": 101}},
		{"/tasks", "/title", M{"title": " "}},
		{"/tasks", "/dueOn", M{"title": "X", "dueOn": "2026-13-01"}},
		{"/tasks", "/hiveId", M{"title": "X", "hiveId": foreign}},
		{"/tasks", "/apiaryId", M{"title": "X", "apiaryId": foreignApiary}},
		{"/tasks", "/apiaryId", M{"title": "X", "hiveId": hive, "apiaryId": apiary}},
	} {
		if p := c.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+test.path, test.body); (*p.Errors)[0].Pointer != test.pointer {
			t.Errorf("%s %v: got %+v", test.path, test.body, *p.Errors)
		}
	}
}

func TestTags(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	hive := c.hive(tenant, "Z006", c.apiary(tenant, "Garden"), nil).Id.String()
	path := tenant + "/tags"
	var first, second api.Tag
	c.expect(http.StatusCreated, "POST", path, M{"type": "nfc", "value": "04A2", "hiveId": hive}, &first)
	c.expect(http.StatusCreated, "POST", path, M{"type": "qr", "value": "04A2"}, &second) // same value, other type

	c.fails(http.StatusConflict, "tag_in_use", "POST", path, M{"type": "nfc", "value": "04A2"})
	c.at("1").fails(http.StatusConflict, "tag_in_use", "PUT", path+"/"+second.Id.String(), M{"type": "nfc", "value": "04A2"})
	other, otto := e.tenant("Other", "otto")
	otto.expect(http.StatusCreated, "POST", other+"/tags", M{"type": "nfc", "value": "04A2"}, nil)

	// Look up a scanned tag.
	var page api.TagPage
	c.expect(http.StatusOK, "GET", path+"?type=nfc&value=04A2", nil, &page)
	if len(page.Items) != 1 || page.Items[0].Id != first.Id || page.Items[0].HiveId.String() != hive {
		t.Errorf("lookup returned %+v", page.Items)
	}
	c.expect(http.StatusOK, "GET", path+"?hiveId="+hive, nil, &page)
	if len(page.Items) != 1 {
		t.Errorf("tags of the hive: %+v", page.Items)
	}

	// The tag of a deleted record can be registered again.
	c.at("1").expect(http.StatusNoContent, "DELETE", path+"/"+first.Id.String(), nil, nil)
	c.expect(http.StatusCreated, "POST", path, M{"type": "nfc", "value": "04A2"}, nil)
}

func TestMoreRecordLists(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	a, b := c.hive(tenant, "A", apiary, nil).Id.String(), c.hive(tenant, "B", apiary, nil).Id.String()
	create := func(path, name string, body M) {
		t.Helper()
		body = maps.Clone(body)
		switch path {
		case "/tasks":
			body["title"] = name
		case "/tags":
			body["type"], body["value"] = "qr", name
		default:
			body["notes"] = name
		}
		c.expect(http.StatusCreated, "POST", tenant+path, body, nil)
	}
	for i, day := range []string{"02", "01", "03"} {
		time := "2026-08-" + day + "T10:00:00Z"
		create("/feedings", day, M{"hiveId": a, "fedAt": time, "type": "syrup", "amount": 1, "unit": "l"})
		create("/harvests", day, M{"hiveId": a, "harvestedAt": time, "weightKg": 1})
		create("/queens", fmt.Sprint(i), M{"hiveId": a})
		create("/tags", fmt.Sprint(i), M{"hiveId": a})
	}
	create("/feedings", "B", M{"hiveId": b, "fedAt": "2026-08-02T11:00:00Z", "type": "syrup", "amount": 1, "unit": "l"})
	create("/harvests", "B", M{"hiveId": b, "harvestedAt": "2026-08-02T11:00:00Z", "weightKg": 1})
	create("/queens", "B", M{"hiveId": b})
	create("/tasks", "never", M{})
	create("/tasks", "late", M{"dueOn": "2026-09-01", "hiveId": a})
	create("/tasks", "someday", M{"hiveId": a})
	create("/tasks", "early", M{"dueOn": "2026-05-01"})
	create("/tasks", "done", M{"dueOn": "2026-04-01", "completedAt": "2026-04-01T10:00:00Z", "hiveId": a})

	list := func(path, query string, sorted bool) string {
		t.Helper()
		got := []string{}
		for cursor := ""; ; {
			var page struct {
				Items      []struct{ Title, Value, Notes string }
				NextCursor string
			}
			c.expect(http.StatusOK, "GET", tenant+path+"?limit=2"+query+cursor, nil, &page)
			for _, i := range page.Items {
				got = append(got, i.Title+i.Value+i.Notes)
			}
			if page.NextCursor == "" {
				break
			}
			cursor = "&cursor=" + page.NextCursor
		}
		if !sorted { // created at the same moment, so the order depends on random IDs
			slices.Sort(got)
		}
		return fmt.Sprint(got)
	}
	ofA, period := "&hiveId="+a, "&from=2026-08-02T10:00:00Z&to=2026-08-03T10:00:00Z"
	for _, test := range []struct {
		path, query, want string
		sorted            bool
	}{
		{"/feedings", "", "[03 B 02 01]", true},
		{"/feedings", ofA + period, "[02]", true},
		{"/harvests", "", "[03 B 02 01]", true},
		{"/harvests", ofA + period, "[02]", true},
		{"/queens", "", "[0 1 2 B]", false},
		{"/queens", ofA, "[0 1 2]", false},
		{"/tags", "", "[0 1 2]", false},
		{"/tasks", ofA, "[done late someday]", true},
		{"/tasks", ofA + "&open=true", "[late someday]", true},
		{"/tasks", "&open=false", "[done]", true},
	} {
		if got := list(test.path, test.query, test.sorted); got != test.want {
			t.Errorf("%s %s: got %s, want %s", test.path, test.query, got, test.want)
		}
	}
	// Tasks without a due date come last.
	if got := list("/tasks", "", true); got != "[done early late never someday]" && got != "[done early late someday never]" {
		t.Errorf("tasks: got %s", got)
	}
}

func TestDeletionOfHiveAndApiary(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	hive, neighbour := c.hive(tenant, "A", apiary, nil), c.hive(tenant, "B", apiary, nil)
	const at = "2026-05-01T10:00:00Z"
	paths := map[string]M{
		"/inspections": {"inspectedAt": at}, "/varroa-counts": {"countedAt": at, "method": "co2", "mites": 1, "bees": 300}, "/queens": {},
		"/feedings": {"fedAt": at, "type": "syrup", "amount": 1, "unit": "l"}, "/harvests": {"harvestedAt": at, "weightKg": 1}, "/tasks": {"title": "X"},
	}
	for path, body := range paths {
		for _, h := range []api.Hive{hive, neighbour} {
			c.expect(http.StatusCreated, "POST", tenant+path, with(body, M{"hiveId": h.Id}), nil)
		}
	}
	var tag api.Tag
	c.expect(http.StatusCreated, "POST", tenant+"/tags", M{"type": "qr", "value": "1", "hiveId": hive.Id}, &tag)
	c.expect(http.StatusCreated, "POST", tenant+"/tasks", M{"title": "Mow", "apiaryId": apiary}, nil)
	cursor := c.changes(tenant, "").NextCursor

	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/hives/"+hive.Id.String(), nil, nil)
	ch := c.changes(tenant, "?cursor="+cursor)
	if len(ch.Deleted) != len(paths)+1 {
		t.Errorf("unexpected deletions: %+v", ch.Deleted)
	}
	if len(ch.Tags) != 1 || ch.Tags[0].Id != tag.Id || ch.Tags[0].HiveId != nil || ch.Tags[0].Version != 2 {
		t.Errorf("the tag was not released: %+v", ch.Tags)
	}
	left := c.changes(tenant, "")
	if len(left.Inspections) != 1 || len(left.VarroaCounts) != 1 || len(left.Queens) != 1 || len(left.Feedings) != 1 || len(left.Harvests) != 1 || len(left.Tasks) != 2 {
		t.Errorf("unexpected records left: %+v", left)
	}

	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/hives/"+neighbour.Id.String(), nil, nil)
	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/apiaries/"+apiary, nil, nil)
	if left := c.changes(tenant, ""); len(left.Tasks) != 0 || len(left.Tags) != 1 {
		t.Errorf("unexpected records left: %+v", left)
	}
}

func TestMoreRecordsStayInTenant(t *testing.T) {
	e := newEnv(t)
	tenant, olga := e.tenant("Bees", "olga")
	other, otto := e.tenant("Other", "otto")
	hive := olga.hive(tenant, "A", olga.apiary(tenant, "Garden"), nil).Id
	viewer := e.member(tenant, olga, "vera", api.Viewer)
	const at = "2026-05-01T10:00:00Z"
	for path, body := range map[string]M{
		"/tags": {"type": "qr", "value": "1"}, "/queens": {}, "/tasks": {"title": "X"},
		"/feedings": {"hiveId": hive, "fedAt": at, "type": "syrup", "amount": 1, "unit": "l"}, "/harvests": {"hiveId": hive, "harvestedAt": at, "weightKg": 1},
	} {
		var record struct{ Id string }
		olga.expect(http.StatusCreated, "POST", tenant+path, body, &record)
		one := path + "/" + record.Id
		viewer.expect(http.StatusOK, "GET", tenant+one, nil, nil)
		viewer.fails(http.StatusForbidden, "forbidden", "POST", tenant+path, body)
		viewer.at("1").fails(http.StatusForbidden, "forbidden", "DELETE", tenant+one, nil)
		otto.fails(http.StatusNotFound, "not_found", "GET", other+one, nil)
		otto.at("1").fails(http.StatusNotFound, "not_found", "DELETE", other+one, nil)
		var page struct{ Items []M }
		otto.expect(http.StatusOK, "GET", other+path, nil, &page)
		if len(page.Items) != 0 {
			t.Errorf("%s: another tenant sees %v", path, page.Items)
		}
	}
}
