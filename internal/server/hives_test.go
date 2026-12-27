package server

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
)

func (c *client) apiary(tenant, name string) string {
	c.e.t.Helper()
	var a api.Apiary
	c.expect(http.StatusCreated, "POST", tenant+"/apiaries", M{"name": name}, &a)
	return a.Id.String()
}

// hiveBody returns a valid hive with some fields replaced; nil removes a field.
func hiveBody(name, apiary string, changes M) M {
	body := M{"name": name, "status": "active", "placements": []M{{"apiaryId": apiary, "since": "2026-04-01T10:00:00Z"}}}
	for k, v := range changes {
		if v == nil {
			delete(body, k)
		} else {
			body[k] = v
		}
	}
	return body
}

func (c *client) hive(tenant, name, apiary string, changes M) api.Hive {
	c.e.t.Helper()
	var h api.Hive
	c.expect(http.StatusCreated, "POST", tenant+"/hives", hiveBody(name, apiary, changes), &h)
	return h
}

func (c *client) changes(tenant, query string) api.Changes {
	c.e.t.Helper()
	var ch api.Changes
	c.expect(http.StatusOK, "GET", tenant+"/changes"+query, nil, &ch)
	return ch
}

func TestApiaries(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	path := tenant + "/apiaries"
	id := uuid.Must(uuid.NewV7()).String()
	body := M{"id": id, "name": " Garden ", "address": "Street 1", "latitude": 48.2437, "longitude": 12.5218, "notes": " "}

	var a api.Apiary
	res := c.expect(http.StatusCreated, "POST", path, body, &a)
	if res.Header.Get("ETag") != `"1"` || a.Version != 1 || a.Name != "Garden" || *a.Latitude != 48.2437 || a.Notes != nil || a.CreatedBy != c.me().User.Id {
		t.Errorf("unexpected apiary: %s %+v", res.Header.Get("ETag"), a)
	}

	// Repeating the creation returns the current record and changes nothing.
	c.at("1").expect(http.StatusOK, "PUT", path+"/"+id, M{"name": "Forest"}, &a)
	a = api.Apiary{}
	c.expect(http.StatusOK, "POST", path, body, &a)
	if a.Name != "Forest" || a.Version != 2 || a.Address != nil {
		t.Errorf("unexpected apiary: %+v", a)
	}

	// Versions.
	c.fails(http.StatusPreconditionRequired, "version_required", "PUT", path+"/"+id, M{"name": "X"})
	c.at("1").fails(http.StatusPreconditionFailed, "version_mismatch", "PUT", path+"/"+id, M{"name": "X"})
	c.at("1").expect(http.StatusOK, "PUT", path+"/"+id, M{"name": "Forest"}, &a) // a repeated update
	if a.Version != 2 {
		t.Errorf("a repeated update created version %d", a.Version)
	}
	c.match = `W/"2"`
	c.expect(http.StatusOK, "PUT", path+"/"+id, M{"name": "Lake"}, nil)

	// Validation.
	c.fails(http.StatusUnprocessableEntity, "invalid", "POST", path, M{"name": "X", "latitude": 48})
	c.fails(http.StatusUnprocessableEntity, "invalid", "POST", path, M{"name": "X", "latitude": 95, "longitude": 1})
	c.fails(http.StatusUnprocessableEntity, "invalid", "POST", path, M{"name": "X", "id": "1"})

	// Deletion.
	c.fails(http.StatusPreconditionRequired, "version_required", "DELETE", path+"/"+id, nil)
	c.at("2").fails(http.StatusPreconditionFailed, "version_mismatch", "DELETE", path+"/"+id, nil)
	c.at("3").expect(http.StatusNoContent, "DELETE", path+"/"+id, nil, nil)
	c.at("3").expect(http.StatusNoContent, "DELETE", path+"/"+id, nil, nil) // a repeated deletion
	c.fails(http.StatusNotFound, "not_found", "GET", path+"/"+id, nil)
	c.at("4").fails(http.StatusNotFound, "not_found", "PUT", path+"/"+id, M{"name": "X"})
	c.fails(http.StatusConflict, "id_deleted", "POST", path, body)
}

func TestRecordsStayInTenant(t *testing.T) {
	e := newEnv(t)
	tenant, olga := e.tenant("Bees", "olga")
	other, otto := e.tenant("Other", "otto")
	apiary := olga.apiary(tenant, "Garden")
	hive := olga.hive(tenant, "Z006", apiary, nil).Id.String()

	// Otto may not reach Olga's records through his own tenant.
	otto.fails(http.StatusNotFound, "not_found", "GET", other+"/apiaries/"+apiary, nil)
	otto.fails(http.StatusNotFound, "not_found", "GET", other+"/hives/"+hive, nil)
	otto.at("1").fails(http.StatusNotFound, "not_found", "PUT", other+"/apiaries/"+apiary, M{"name": "X"})
	otto.at("1").fails(http.StatusNotFound, "not_found", "DELETE", other+"/hives/"+hive, nil)
	otto.fails(http.StatusConflict, "id_in_use", "POST", other+"/apiaries", M{"id": apiary, "name": "X"})
	otto.fails(http.StatusUnprocessableEntity, "invalid", "POST", other+"/hives", hiveBody("X", apiary, nil))
	mine := otto.apiary(other, "Mine")
	otto.fails(http.StatusUnprocessableEntity, "invalid", "POST", other+"/hives", hiveBody("X", mine, M{"splitFromHiveId": hive}))
	if ch := otto.changes(other, ""); len(ch.Apiaries) != 1 || len(ch.Hives) != 0 {
		t.Errorf("unexpected changes: %+v", ch)
	}

	viewer := e.member(tenant, olga, "vera", api.Viewer)
	viewer.expect(http.StatusOK, "GET", tenant+"/hives/"+hive, nil, nil)
	viewer.fails(http.StatusForbidden, "forbidden", "POST", tenant+"/apiaries", M{"name": "X"})
	viewer.at("1").fails(http.StatusForbidden, "forbidden", "DELETE", tenant+"/hives/"+hive, nil)
	editor := e.member(tenant, olga, "emil", api.Editor)
	editor.apiary(tenant, "By Emil")
	// An ID cannot be reused for another type of record.
	editor.fails(http.StatusConflict, "id_in_use", "POST", tenant+"/apiaries", M{"id": hive, "name": "X"})
}

func TestHives(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	garden, forest := c.apiary(tenant, "Garden"), c.apiary(tenant, "Forest")
	path := tenant + "/hives"

	h := c.hive(tenant, "Z006", garden, M{"kind": "production", "broodSetup": M{"initialLayers": 2, "initialFrames": 20}})
	if h.ApiaryId.String() != garden || h.BroodState.Status != api.Ok || *h.BroodSetup.FramesPerLayer != 10 ||
		h.HoneyState.Layers != 0 || h.HoneyState.Status != api.Ok {
		t.Errorf("unexpected hive: %+v", h)
	}
	if plain := c.hive(tenant, "Z007", garden, nil); plain.BroodState != nil || plain.HoneySetup != nil {
		t.Errorf("sections must be absent: %+v", plain)
	}
	if odd := c.hive(tenant, "Z008", garden, M{"broodSetup": M{"initialLayers": 1, "initialFrames": 11}}); odd.BroodState.Status != api.Unexplained {
		t.Errorf("11 frames in one layer: %+v", odd.BroodState)
	}

	// Moving: the order of the entries does not matter, the latest is current.
	moved := hiveBody("Z006", garden, M{"placements": []M{
		{"apiaryId": forest, "since": "2026-07-01T12:00:00+02:00"}, {"apiaryId": garden, "since": "2026-04-01T10:00:00Z"},
	}})
	one := path + "/" + h.Id.String()
	h = api.Hive{}
	c.at("1").expect(http.StatusOK, "PUT", one, moved, &h)
	if h.ApiaryId.String() != forest || len(h.Placements) != 2 || h.Placements[0].ApiaryId.String() != garden || h.BroodSetup != nil {
		t.Errorf("unexpected hive after move: %+v", h)
	}
	c.at("1").expect(http.StatusOK, "PUT", one, moved, &h) // repeated
	if h.Version != 2 {
		t.Errorf("a repeated update created version %d", h.Version)
	}
	c.at("1").fails(http.StatusPreconditionFailed, "version_mismatch", "PUT", one, hiveBody("Z006", garden, nil))

	// Filters and paging.
	list := func(query string) api.HivePage {
		t.Helper()
		var page api.HivePage
		c.expect(http.StatusOK, "GET", path+query, nil, &page)
		return page
	}
	if p := list("?apiaryId=" + forest); len(p.Items) != 1 || p.Items[0].Name != "Z006" {
		t.Errorf("unexpected hives in the forest: %+v", p.Items)
	}
	if p := list("?status=dead"); p.Items == nil || len(p.Items) != 0 {
		t.Errorf("unexpected dead hives: %+v", p.Items)
	}
	c.hive(tenant, "Z006", garden, nil) // names may repeat, also across pages
	var names []string
	for query := "?limit=1"; ; {
		p := list(query)
		names = append(names, p.Items[0].Name)
		if p.NextCursor == nil {
			break
		}
		query = "?limit=1&cursor=" + *p.NextCursor
	}
	if fmt.Sprint(names) != "[Z006 Z006 Z007 Z008]" {
		t.Errorf("unexpected order: %v", names)
	}
	c.fails(http.StatusBadRequest, "bad_cursor", "GET", path+"?cursor=!", nil)
}

func TestHiveValidation(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	garden := c.apiary(tenant, "Garden")
	mother := c.hive(tenant, "Mother", garden, nil).Id.String()
	when, unknown := "2026-08-01T00:00:00Z", uuid.NewString()
	self := uuid.NewString()

	for name, tc := range map[string]struct {
		changes       M
		pointer, code string
	}{
		"dead without date":     {M{"status": "dead"}, "/statusChangedAt", "required"},
		"active with date":      {M{"statusChangedAt": when}, "/statusChangedAt", "not_allowed"},
		"merged without target": {M{"status": "merged", "statusChangedAt": when}, "/mergedIntoHiveId", "required"},
		"sold with target":      {M{"status": "sold", "statusChangedAt": when, "mergedIntoHiveId": mother}, "/mergedIntoHiveId", "not_allowed"},
		"unknown target":        {M{"status": "merged", "statusChangedAt": when, "mergedIntoHiveId": unknown}, "/mergedIntoHiveId", "not_found"},
		"unknown mother":        {M{"splitFromHiveId": unknown}, "/splitFromHiveId", "not_found"},
		"own mother":            {M{"id": self, "splitFromHiveId": self}, "/splitFromHiveId", "self_reference"},
		"honey without brood":   {M{"honeySetup": M{"initialLayers": 1, "initialFrames": 10}}, "/broodSetup", "required"},
		"no placement":          {M{"placements": []M{}}, "/placements", "minItems"},
		"unknown apiary":        {M{"placements": []M{{"apiaryId": unknown, "since": when}}}, "/placements/0/apiaryId", "not_found"},
		"two at one time":       {M{"placements": []M{{"apiaryId": garden, "since": when}, {"apiaryId": garden, "since": when}}}, "/placements/1/since", "duplicate"},
		"negative frames":       {M{"broodSetup": M{"initialLayers": 1, "initialFrames": -1}}, "/broodSetup/initialFrames", "minimum"},
	} {
		t.Run(name, func(t *testing.T) {
			p := c.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/hives", hiveBody("X", garden, tc.changes))
			if f := (*p.Errors)[0]; f.Pointer != tc.pointer || f.Code != tc.code {
				t.Errorf("got %+v", f)
			}
		})
	}
	// A rejected hive leaves nothing behind, so its ID can still be used.
	c.expect(http.StatusCreated, "POST", tenant+"/hives", hiveBody("X", garden, M{"id": self}), nil)
	c.expect(http.StatusCreated, "POST", tenant+"/hives", hiveBody("Y", garden, M{"status": "merged", "statusChangedAt": when, "mergedIntoHiveId": mother}), nil)
}

func TestDeletionKeepsReferences(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	garden, forest := c.apiary(tenant, "Garden"), c.apiary(tenant, "Forest")
	mother := c.hive(tenant, "Mother", forest, M{"placements": []M{
		{"apiaryId": garden, "since": "2026-04-01T00:00:00Z"}, {"apiaryId": forest, "since": "2026-05-01T00:00:00Z"},
	}}).Id.String()
	child := c.hive(tenant, "Child", forest, M{"splitFromHiveId": mother}).Id.String()

	c.at("1").fails(http.StatusConflict, "apiary_in_use", "DELETE", tenant+"/apiaries/"+garden, nil) // only in the history
	c.at("1").fails(http.StatusConflict, "hive_in_use", "DELETE", tenant+"/hives/"+mother, nil)
	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/hives/"+child, nil, nil)
	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/hives/"+mother, nil, nil)
	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/apiaries/"+garden, nil, nil)
}

func TestChanges(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	if ch := c.changes(tenant, ""); ch.NextCursor != "0" || ch.HasMore || ch.Hives == nil || ch.Photos == nil {
		t.Errorf("unexpected first synchronisation: %+v", ch)
	}
	garden, forest := c.apiary(tenant, "Garden"), c.apiary(tenant, "Forest")
	hive := c.hive(tenant, "Z006", garden, nil).Id.String()

	// The first synchronisation in pages.
	first := c.changes(tenant, "?limit=2")
	if len(first.Apiaries) != 2 || len(first.Hives) != 0 || !first.HasMore {
		t.Fatalf("unexpected first page: %+v", first)
	}
	// Changes between two pages must not get lost.
	c.at("1").expect(http.StatusOK, "PUT", tenant+"/apiaries/"+garden, M{"name": "Garden 2"}, nil)
	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/apiaries/"+forest, nil, nil)
	second := c.changes(tenant, "?cursor="+first.NextCursor)
	if len(second.Hives) != 1 || len(second.Hives[0].Placements) != 1 || len(second.Apiaries) != 1 || second.Apiaries[0].Name != "Garden 2" ||
		len(second.Deleted) != 1 || second.Deleted[0].Id.String() != forest || second.Deleted[0].Type != api.RecordTypeApiary || second.HasMore {
		t.Fatalf("unexpected second page: %+v", second)
	}

	// Nothing new; a repeated update is no change either.
	c.at("1").expect(http.StatusOK, "PUT", tenant+"/apiaries/"+garden, M{"name": "Garden 2"}, nil)
	again := c.changes(tenant, "?cursor="+second.NextCursor)
	if len(again.Apiaries)+len(again.Hives)+len(again.Deleted) != 0 || again.NextCursor != second.NextCursor {
		t.Errorf("unexpected changes: %+v", again)
	}
	c.at("1").expect(http.StatusOK, "PUT", tenant+"/hives/"+hive, hiveBody("Z006 b", garden, nil), nil)
	if ch := c.changes(tenant, "?cursor="+second.NextCursor); len(ch.Hives) != 1 || ch.Hives[0].Version != 2 {
		t.Errorf("unexpected changes: %+v", ch)
	}

	// A new client receives no deletions.
	if ch := c.changes(tenant, ""); len(ch.Deleted) != 0 || len(ch.Apiaries) != 1 || len(ch.Hives) != 1 {
		t.Errorf("unexpected first synchronisation: %+v", ch)
	}
	c.fails(http.StatusGone, "cursor_gone", "GET", tenant+"/changes?cursor=999", nil)
	c.fails(http.StatusBadRequest, "bad_cursor", "GET", tenant+"/changes?cursor=x", nil)
}

// Every change must reach a client that synchronises while others write.
func TestConcurrentWrites(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	var token api.ApiTokenCreated
	c.expect(http.StatusCreated, "POST", tenant+"/api-tokens", M{"name": "x", "role": "editor"}, &token)

	const writers, each = 8, 10
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			script := e.script(token.Secret)
			for i := range each {
				script.expect(http.StatusCreated, "POST", tenant+"/apiaries", M{"name": fmt.Sprint(w, "-", i)}, nil)
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()

	seen, query, finished := map[string]bool{}, "", false
	for {
		ch := c.changes(tenant, query)
		for _, a := range ch.Apiaries {
			seen[a.Name] = true
		}
		query = "?cursor=" + ch.NextCursor
		if finished && !ch.HasMore {
			break
		}
		select {
		case <-done:
			finished = true
		default:
		}
	}
	if len(seen) != writers*each {
		t.Errorf("got %d of %d records", len(seen), writers*each)
	}
}
