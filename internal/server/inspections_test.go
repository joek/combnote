package server

import (
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"testing"

	"github.com/joek/combnote/internal/api"
)

func (c *client) inspect(tenant string, hive api.Hive, date string, fields M) api.Inspection {
	c.e.t.Helper()
	body := M{"hiveId": hive.Id, "inspectedAt": date + "T10:00:00Z"}
	maps.Copy(body, fields)
	var i api.Inspection
	c.expect(http.StatusCreated, "POST", tenant+"/inspections", body, &i)
	return i
}

func (c *client) getHive(tenant string, hive api.Hive) api.Hive {
	c.e.t.Helper()
	var h api.Hive
	c.expect(http.StatusOK, "GET", tenant+"/hives/"+hive.Id.String(), nil, &h)
	return h
}

func wantState(t *testing.T, what string, got *api.SectionState, layers, frames int, status api.FrameStatus) {
	t.Helper()
	if want := (api.SectionState{Layers: layers, Frames: frames, Status: status}); got == nil || *got != want {
		t.Errorf("%s: got %+v, want %+v", what, got, want)
	}
}

// Every field must survive creation, reading, listing, updating and synchronisation.
func TestInspectionFields(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	hive := c.hive(tenant, "Z006", c.apiary(tenant, "Garden"), nil)
	path := tenant + "/inspections"
	full := M{
		"hiveId": hive.Id.String(), "inspectedAt": "2026-05-04T10:00:00Z", "queenSeen": false,
		"eggs": 2.0, "openBrood": 4.0, "cappedBrood": 3.5,
		"broodSection": M{"layersAdded": 1.0, "foundationFramesAdded": 2.0, "drawnFramesAdded": 3.0, "broodFramesAdded": -4.0, "foodFramesAdded": 5.0, "deviationReason": "a"},
		"honeySection": M{"layersAdded": -1.0, "foundationFramesAdded": 6.0, "drawnFramesAdded": 7.0, "honeyFramesAdded": -8.0, "deviationReason": "b"},
		"swarmCells":   "capped", "swarmCellsRemoved": true, "strength": 0.5, "combCalmness": 1.5, "gentleness": 0.0,
		"weather": "sunny", "temperatureC": -2.5, "droneBroodCut": true, "hiveWeightKg": 37.4, "notes": "Swarm mood",
	}
	check := func(what string, got M) {
		t.Helper()
		for k, v := range full {
			if !reflect.DeepEqual(got[k], v) {
				t.Errorf("%s: %s is %v, want %v", what, k, got[k], v)
			}
		}
		if len(got) != len(full)+6 { // id, version, and who and when
			t.Errorf("%s: unexpected fields: %v", what, got)
		}
	}
	var one M
	c.expect(http.StatusCreated, "POST", path, full, &one)
	check("created", one)
	id := one["id"].(string)

	minimal := M{"hiveId": hive.Id.String(), "inspectedAt": "2026-05-05T10:00:00Z", "broodSection": M{}, "honeySection": M{"deviationReason": " "}}
	one = nil
	c.at("1").expect(http.StatusOK, "PUT", path+"/"+id, minimal, &one)
	if len(one) != 8 {
		t.Errorf("fields were not cleared: %v", one)
	}
	one = nil
	c.at("2").expect(http.StatusOK, "PUT", path+"/"+id, full, &one)
	check("updated", one)
	var page struct{ Items []M }
	c.expect(http.StatusOK, "GET", path, nil, &page)
	check("listed", page.Items[0])
	var ch struct{ Inspections []M }
	c.expect(http.StatusOK, "GET", tenant+"/changes", nil, &ch)
	check("synchronised", ch.Inspections[0])
}

func TestInspectionValidation(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	hive := c.hive(tenant, "Z006", c.apiary(tenant, "Garden"), nil)
	other, otto := e.tenant("Other", "otto")
	foreign := otto.hive(other, "X", otto.apiary(other, "Y"), nil)
	for pointer, fields := range map[string]M{
		"/hiveId":                   {"hiveId": foreign.Id},
		"/eggs":                     {"eggs": 4.5},
		"/strength":                 {"strength": 1.3},
		"/swarmCells":               {"swarmCells": "many"},
		"/hiveWeightKg":             {"hiveWeightKg": -1},
		"/broodSection/layersAdded": {"broodSection": M{"layersAdded": 1e6}},
	} {
		body := M{"hiveId": hive.Id, "inspectedAt": "2026-05-04T10:00:00Z"}
		maps.Copy(body, fields)
		if p := c.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/inspections", body); (*p.Errors)[0].Pointer != pointer {
			t.Errorf("%s: got %+v", pointer, *p.Errors)
		}
	}
}

func TestLayersAndFrames(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	hive := c.hive(tenant, "Z006", apiary, M{"broodSetup": M{"initialLayers": 1, "initialFrames": 10}})

	// A second brood layer and a honey layer.
	c.inspect(tenant, hive, "2026-04-10", M{
		"broodSection": M{"layersAdded": 1, "foundationFramesAdded": 7, "drawnFramesAdded": 3},
		"honeySection": M{"layersAdded": 1, "drawnFramesAdded": 10},
	})
	h := c.getHive(tenant, hive)
	wantState(t, "brood after 10 to 20", h.BroodState, 2, 20, api.Ok)
	wantState(t, "honey", h.HoneyState, 1, 10, api.Ok)
	if h.Version != 1 {
		t.Errorf("the hive itself was not edited, but has version %d", h.Version)
	}

	// One frame more, first without and then with a reason. Honey is not affected.
	extra := c.inspect(tenant, hive, "2026-04-20", M{"broodSection": M{"drawnFramesAdded": 1}})
	h = c.getHive(tenant, hive)
	wantState(t, "brood with 21 frames", h.BroodState, 2, 21, api.Unexplained)
	wantState(t, "honey", h.HoneyState, 1, 10, api.Ok)
	path := tenant + "/inspections/" + extra.Id.String()
	body := M{"hiveId": hive.Id, "inspectedAt": extra.InspectedAt, "broodSection": M{"drawnFramesAdded": 1, "deviationReason": "drone frame"}}
	c.at("1").expect(http.StatusOK, "PUT", path, body, nil)
	wantState(t, "brood with a reason", c.getHive(tenant, hive).BroodState, 2, 21, api.Explained)

	// An inspection without an entry for the section keeps the reason, also if the
	// other section has an entry.
	c.inspect(tenant, hive, "2026-04-25", M{"honeySection": M{"layersAdded": -1, "honeyFramesAdded": -10}})
	h = c.getHive(tenant, hive)
	wantState(t, "brood still explained", h.BroodState, 2, 21, api.Explained)
	wantState(t, "honey removed", h.HoneyState, 0, 0, api.Ok)

	// An older inspection that arrives late counts, but is not the latest.
	c.inspect(tenant, hive, "2026-04-15", M{"broodSection": M{"layersAdded": 1, "foodFramesAdded": 10}})
	wantState(t, "brood after a late inspection", c.getHive(tenant, hive).BroodState, 3, 31, api.Explained)

	// Deleting an inspection takes its changes back.
	c.at("2").expect(http.StatusNoContent, "DELETE", path, nil, nil)
	wantState(t, "brood after deletion", c.getHive(tenant, hive).BroodState, 3, 30, api.Ok)

	// More removed than there was.
	c.inspect(tenant, hive, "2026-05-01", M{"broodSection": M{"layersAdded": -4, "broodFramesAdded": -40}})
	wantState(t, "brood below zero", c.getHive(tenant, hive).BroodState, -1, -10, api.Unexplained)

	// A reason alone explains a hive that starts with an odd number.
	odd := c.hive(tenant, "Z007", apiary, M{"broodSetup": M{"initialLayers": 1, "initialFrames": 11}})
	c.inspect(tenant, odd, "2026-04-10", M{"broodSection": M{"deviationReason": "narrow frames"}})
	wantState(t, "odd start", c.getHive(tenant, odd).BroodState, 1, 11, api.Explained)

	// Lists show the same as single hives.
	var page api.HivePage
	c.expect(http.StatusOK, "GET", tenant+"/hives", nil, &page)
	wantState(t, "listed Z006", page.Items[0].BroodState, -1, -10, api.Unexplained)
	wantState(t, "listed Z007", page.Items[1].BroodState, 1, 11, api.Explained)
}

func TestInspectionsReachOfflineClients(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	setup := M{"broodSetup": M{"initialLayers": 1, "initialFrames": 10}}
	a, b := c.hive(tenant, "A", apiary, setup), c.hive(tenant, "B", apiary, setup)
	cursor := c.changes(tenant, "").NextCursor
	next := func() api.Changes {
		t.Helper()
		ch := c.changes(tenant, "?cursor="+cursor)
		cursor = ch.NextCursor
		return ch
	}

	// Without frames, only the inspection is new.
	plain := c.inspect(tenant, a, "2026-04-10", M{"hiveWeightKg": 30})
	if ch := next(); len(ch.Inspections) != 1 || len(ch.Hives) != 0 {
		t.Errorf("unexpected changes: %+v", ch)
	}
	// With frames, the hive has a new total.
	framed := c.inspect(tenant, a, "2026-04-11", M{"broodSection": M{"layersAdded": 1, "drawnFramesAdded": 10}})
	ch := next()
	if len(ch.Inspections) != 1 || len(ch.Hives) != 1 {
		t.Fatalf("unexpected changes: %+v", ch)
	}
	wantState(t, "synchronised hive", ch.Hives[0].BroodState, 2, 20, api.Ok)

	// Moving the inspection to another hive changes both.
	c.at("1").expect(http.StatusOK, "PUT", tenant+"/inspections/"+framed.Id.String(),
		M{"hiveId": b.Id, "inspectedAt": framed.InspectedAt, "broodSection": M{"layersAdded": 1, "drawnFramesAdded": 10}}, nil)
	if ch := next(); len(ch.Hives) != 2 {
		t.Errorf("unexpected changes: %+v", ch)
	}
	wantState(t, "A", c.getHive(tenant, a).BroodState, 1, 10, api.Ok)
	wantState(t, "B", c.getHive(tenant, b).BroodState, 2, 20, api.Ok)

	// The version of the hive is unchanged, so editing it still works.
	c.at("1").expect(http.StatusOK, "PUT", tenant+"/hives/"+b.Id.String(), hiveBody("B2", apiary, setup), nil)
	next()

	// Deleting a hive deletes its inspections, and clients learn about both.
	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/hives/"+a.Id.String(), nil, nil)
	c.fails(http.StatusNotFound, "not_found", "GET", tenant+"/inspections/"+plain.Id.String(), nil)
	if ch := next(); len(ch.Deleted) != 2 || ch.Deleted[0].Id != plain.Id || ch.Deleted[1].Id != a.Id {
		t.Errorf("unexpected deletions: %+v", ch.Deleted)
	}
}

func TestListInspections(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	a, b := c.hive(tenant, "A", apiary, nil), c.hive(tenant, "B", apiary, nil)
	for _, date := range []string{"2026-04-02", "2026-04-01", "2026-04-03", "2026-04-02"} {
		c.inspect(tenant, a, date, nil)
	}
	c.inspect(tenant, b, "2026-04-02", nil)
	list := func(query string) string {
		t.Helper()
		var days []int
		for cursor := ""; ; {
			var page api.InspectionPage
			c.expect(http.StatusOK, "GET", tenant+"/inspections?limit=2"+query+cursor, nil, &page)
			for _, i := range page.Items {
				days = append(days, i.InspectedAt.Day())
			}
			if page.NextCursor == nil {
				return fmt.Sprint(days)
			}
			cursor = "&cursor=" + *page.NextCursor
		}
	}
	for query, want := range map[string]string{
		"":                         "[3 2 2 2 1]",
		"&hiveId=" + a.Id.String(): "[3 2 2 1]",
		"&from=2026-04-02T10:00:00Z&to=2026-04-03T10:00:00Z": "[2 2 2]", // from is included, to is not
	} {
		if got := list(query); got != want {
			t.Errorf("%q: got %s, want %s", query, got, want)
		}
	}
	c.fails(http.StatusBadRequest, "bad_request", "GET", tenant+"/inspections?from=yesterday", nil)
}
