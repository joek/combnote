package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

func (c *client) product(tenant, name string) api.TreatmentProduct {
	c.e.t.Helper()
	var p api.TreatmentProduct
	c.expect(http.StatusCreated, "POST", tenant+"/treatment-products", M{"name": name, "defaultWithdrawalDays": 0, "defaultEffectDays": 14}, &p)
	return p
}

// treatmentBody describes a treatment with one dose on each of the days.
func treatmentBody(hive api.Hive, product api.TreatmentProduct, kind string, effectDays int, days ...string) M {
	applications := []M{}
	for _, day := range days {
		applications = append(applications, M{"appliedAt": day + "T10:00:00Z", "amount": 2, "unit": "g"})
	}
	return M{"hiveId": hive.Id, "productId": product.Id, "type": kind, "method": "vaporisation", "applications": applications, "effectDays": effectDays, "withdrawalDays": 0}
}

func (c *client) treat(tenant string, body M) api.Treatment {
	c.e.t.Helper()
	var t api.Treatment
	c.expect(http.StatusCreated, "POST", tenant+"/treatments", body, &t)
	return t
}

func (c *client) sample(tenant string, hive api.Hive, day string, mites int) api.VarroaCount {
	c.e.t.Helper()
	var v api.VarroaCount
	c.expect(http.StatusCreated, "POST", tenant+"/varroa-counts", M{"hiveId": hive.Id, "method": "sugar_roll", "mites": mites, "bees": 300, "countedAt": day + "T10:00:00Z"}, &v)
	return v
}

func with(body, changes M) M {
	b := maps.Clone(body)
	maps.Copy(b, changes)
	return b
}

// checkFields checks that every field survives creation, reading, updating,
// listing and synchronisation, and that optional fields can be cleared.
func (c *client) checkFields(tenant, path, list string, full, minimal M, calculated int) {
	t := c.e.t
	t.Helper()
	const common = 6 // id, version, and who and when
	check := func(what string, got, want M) {
		t.Helper()
		for k, v := range want {
			if !reflect.DeepEqual(got[k], v) {
				t.Errorf("%s: %s is %v, want %v", what, k, got[k], v)
			}
		}
		if len(got) != len(want)+common+calculated {
			t.Errorf("%s: unexpected fields: %v", what, got)
		}
	}
	var created, read, unchanged, cleared, updated M
	c.expect(http.StatusCreated, "POST", tenant+path, full, &created)
	check("created", created, full)
	one := tenant + path + "/" + created["id"].(string)
	c.expect(http.StatusOK, "GET", one, nil, &read)
	check("read", read, full)
	c.at("1").expect(http.StatusOK, "PUT", one, full, &unchanged)
	if unchanged["version"] != 1.0 {
		t.Errorf("saving the same content created version %v", unchanged["version"])
	}
	c.at("1").expect(http.StatusOK, "PUT", one, minimal, &cleared)
	check("cleared", cleared, minimal)
	c.at("2").expect(http.StatusOK, "PUT", one, full, &updated)
	check("updated", updated, full)
	var page struct{ Items []M }
	c.expect(http.StatusOK, "GET", tenant+path, nil, &page)
	check("listed", page.Items[0], full)
	changes := map[string]any{}
	c.expect(http.StatusOK, "GET", tenant+"/changes", nil, &changes)
	check("synchronised", changes[list].([]any)[0].(map[string]any), full)
}

func TestVarroaFields(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	hive := c.hive(tenant, "Z006", c.apiary(tenant, "Garden"), nil)
	c.checkFields(tenant, "/varroa-counts", "varroaCounts",
		M{"hiveId": hive.Id.String(), "method": "mite_drop", "mites": 9.0, "periodStart": "2026-07-01T10:00:00Z", "countedAt": "2026-07-04T10:00:00Z", "notes": "a"},
		M{"hiveId": hive.Id.String(), "method": "co2", "mites": 0.0, "bees": 300.0, "countedAt": "2026-07-05T10:00:00Z"}, 1)
	c.checkFields(tenant, "/treatment-products", "treatmentProducts",
		M{"name": "Strips", "activeSubstance": "Amitraz", "defaultWithdrawalDays": 3.0, "defaultEffectDays": 14.0, "notes": "b"},
		M{"name": "Acid", "defaultWithdrawalDays": 0.0, "defaultEffectDays": 0.0}, 0)

	a, b := c.product(tenant, "A").Id.String(), c.product(tenant, "B").Id.String()
	first := map[string]any{"appliedAt": "2026-08-01T10:00:00Z", "amount": 2.0, "unit": "strip"}
	c.checkFields(tenant, "/treatments", "treatments",
		M{
			"hiveId": hive.Id.String(), "productId": a, "type": "continuous", "method": "strips", "removedAt": "2026-09-20T10:00:00Z",
			"effectDays": 7.0, "withdrawalDays": 3.0, "veterinarian": "Dr. Vet", "notes": "c",
			"applications": []any{map[string]any{
				"appliedAt": "2026-08-01T10:00:00Z", "amount": 2.5, "unit": "strip", "batchNumber": "L1", "supplierName": "Shop",
				"supplierAddress": "Street 1", "receiptNumber": "R1", "durationDays": 50.0, "treatedBy": "Olga", "notes": "d",
			}},
		},
		M{
			"hiveId": hive.Id.String(), "productId": b, "type": "repeated", "method": "other", "effectDays": 0.0, "withdrawalDays": 0.0,
			"applications": []any{first, map[string]any{"appliedAt": "2026-08-05T10:00:00Z", "amount": 0.0, "unit": "ml"}},
		}, 3)
}

func TestVarroaCounts(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	hive := c.hive(tenant, "Z006", c.apiary(tenant, "Garden"), nil)
	drop := M{"hiveId": hive.Id, "method": "mite_drop", "mites": 9, "periodStart": "2026-07-01T10:00:00Z", "countedAt": "2026-07-04T22:00:00Z"}
	roll := M{"hiveId": hive.Id, "method": "sugar_roll", "mites": 9, "bees": 300, "countedAt": "2026-07-04T10:00:00Z"}
	for _, test := range []struct {
		body  M
		value float64
		unit  api.VarroaResultUnit
	}{
		{drop, 9 / 3.5, api.MitesPerDay},
		{roll, 3, api.MitesPer100Bees},
		{with(roll, M{"mites": 0}), 0, api.MitesPer100Bees},
	} {
		var v api.VarroaCount
		c.expect(http.StatusCreated, "POST", tenant+"/varroa-counts", test.body, &v)
		if v.Result == nil || math.Abs(v.Result.Value-test.value) > 1e-9 || v.Result.Unit != test.unit {
			t.Errorf("%v: got %+v", test.body, v.Result)
		}
	}
	for _, test := range []struct {
		body    M
		pointer string
	}{
		{with(drop, M{"periodStart": nil}), "/periodStart"},
		{with(drop, M{"periodStart": drop["countedAt"]}), "/periodStart"},
		{with(drop, M{"bees": 300}), "/bees"},
		{with(roll, M{"bees": 0}), "/bees"},
		{with(roll, M{"periodStart": "2026-07-01T10:00:00Z"}), "/periodStart"},
		{with(roll, M{"mites": -1}), "/mites"},
		{with(roll, M{"method": "guess"}), "/method"},
		{with(roll, M{"hiveId": "00000000-0000-4000-8000-000000000000"}), "/hiveId"},
	} {
		if test.body["periodStart"] == nil {
			delete(test.body, "periodStart")
		}
		if p := c.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/varroa-counts", test.body); (*p.Errors)[0].Pointer != test.pointer {
			t.Errorf("%v: got %+v", test.body, *p.Errors)
		}
	}
	delete(roll, "bees")
	if p := c.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/varroa-counts", roll); (*p.Errors)[0].Pointer != "/bees" || (*p.Errors)[0].Code != "required" {
		t.Errorf("sample without bees: got %+v", *p.Errors)
	}
}

func TestTreatmentTimes(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	hive, product := c.hive(tenant, "Z006", c.apiary(tenant, "Garden"), nil), c.product(tenant, "Acid")
	check := func(what string, got api.Treatment, started, ended, effectUntil string) {
		t.Helper()
		day := func(v *time.Time) string {
			if v == nil {
				return ""
			}
			return v.Format(time.DateOnly)
		}
		if day(got.StartedAt) != started || day(got.EndedAt) != ended || day(got.EffectUntil) != effectUntil {
			t.Errorf("%s: got %s, %s, %s", what, day(got.StartedAt), day(got.EndedAt), day(got.EffectUntil))
		}
	}
	check("single", c.treat(tenant, treatmentBody(hive, product, "single", 14, "2026-12-23")), "2026-12-23", "2026-12-23", "2027-01-06")

	// Doses are put in order, and a further dose moves the end.
	body := treatmentBody(hive, product, "repeated", 10, "2026-08-09", "2026-08-01", "2026-08-05")
	repeated := c.treat(tenant, body)
	check("repeated", repeated, "2026-08-01", "2026-08-09", "2026-08-19")
	if a := repeated.Applications; a[0].AppliedAt.Day() != 1 || a[1].AppliedAt.Day() != 5 || a[2].AppliedAt.Day() != 9 {
		t.Errorf("applications are not in order: %+v", a)
	}
	path := tenant + "/treatments/" + repeated.Id.String()
	c.at("1").expect(http.StatusOK, "PUT", path, treatmentBody(hive, product, "repeated", 10, "2026-08-01", "2026-08-05", "2026-08-09", "2026-08-13"), &repeated)
	check("one more dose", repeated, "2026-08-01", "2026-08-13", "2026-08-23")
	if repeated.Version != 2 || len(repeated.Applications) != 4 {
		t.Errorf("got %+v", repeated)
	}

	strips := treatmentBody(hive, product, "continuous", 7, "2026-08-01")
	running := c.treat(tenant, strips)
	check("running", running, "2026-08-01", "", "")
	var removed api.Treatment
	c.at("1").expect(http.StatusOK, "PUT", tenant+"/treatments/"+running.Id.String(), with(strips, M{"removedAt": "2026-09-20T10:00:00Z"}), &removed)
	check("removed", removed, "2026-08-01", "2026-09-20", "2026-09-27")

	other, otto := e.tenant("Other", "otto")
	foreign := otto.product(other, "Acid")
	single := treatmentBody(hive, product, "single", 0, "2026-08-01")
	for _, test := range []struct {
		body    M
		pointer string
	}{
		{treatmentBody(hive, product, "single", 0, "2026-08-01", "2026-08-02"), "/applications"},
		{treatmentBody(hive, product, "continuous", 0, "2026-08-01", "2026-08-02"), "/applications"},
		{treatmentBody(hive, product, "repeated", 0), "/applications"},
		{with(single, M{"removedAt": "2026-09-20T10:00:00Z"}), "/removedAt"},
		{with(strips, M{"removedAt": "2026-08-01T10:00:00Z"}), "/removedAt"},
		{with(single, M{"productId": foreign.Id}), "/productId"},
		{with(single, M{"hiveId": foreign.Id}), "/hiveId"},
		{with(single, M{"effectDays": 366}), "/effectDays"},
		{with(single, M{"applications": []M{{"appliedAt": "2026-08-01T10:00:00Z", "amount": 1, "unit": "litre"}}}), "/applications/0/unit"},
	} {
		if p := c.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/treatments", test.body); (*p.Errors)[0].Pointer != test.pointer {
			t.Errorf("%v: got %+v", test.body, *p.Errors)
		}
	}
}

func TestVarroaLists(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	a, b := c.hive(tenant, "A", apiary, nil), c.hive(tenant, "B", apiary, nil)
	products := []api.TreatmentProduct{c.product(tenant, "Z"), c.product(tenant, "X"), c.product(tenant, "Y")}
	for i, day := range []string{"2026-08-02", "2026-08-01", "2026-08-03", "2026-08-02"} {
		c.sample(tenant, a, day, i)
		c.treat(tenant, treatmentBody(a, products[0], "repeated", 0, day, "2026-08-20"))
	}
	c.sample(tenant, b, "2026-08-02", 9)
	c.treat(tenant, treatmentBody(b, products[0], "single", 0, "2026-08-02"))

	type page struct {
		Items []struct {
			Name         string
			CountedAt    time.Time
			StartedAt    time.Time
			Applications []M
		}
		NextCursor string
	}
	list := func(path, query string) string {
		t.Helper()
		var got []any
		for cursor := ""; ; {
			var p page
			c.expect(http.StatusOK, "GET", tenant+path+"?limit=2"+query+cursor, nil, &p)
			for _, i := range p.Items {
				switch path {
				case "/varroa-counts":
					got = append(got, i.CountedAt.Day())
				case "/treatments":
					got = append(got, fmt.Sprintf("%dx%d", i.StartedAt.Day(), len(i.Applications)))
				default:
					got = append(got, i.Name)
				}
			}
			if p.NextCursor == "" {
				return fmt.Sprint(got)
			}
			cursor = "&cursor=" + p.NextCursor
		}
	}
	ofA, period := "&hiveId="+a.Id.String(), "&from=2026-08-02T10:00:00Z&to=2026-08-03T10:00:00Z"
	for _, test := range []struct{ path, query, want string }{
		{"/varroa-counts", "", "[3 2 2 2 1]"},
		{"/varroa-counts", ofA, "[3 2 2 1]"},
		{"/varroa-counts", period, "[2 2 2]"},
		{"/treatments", ofA, "[3x2 2x2 2x2 1x2]"},
		{"/treatments", ofA + period, "[2x2 2x2]"},
		{"/treatment-products", "", "[X Y Z]"},
	} {
		if got := list(test.path, test.query); got != test.want {
			t.Errorf("%s %s: got %s, want %s", test.path, test.query, got, test.want)
		}
	}
}

func TestVarroaDeletion(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	hive, product := c.hive(tenant, "Z006", c.apiary(tenant, "Garden"), nil), c.product(tenant, "Acid")
	count, treatment := c.sample(tenant, hive, "2026-08-01", 3), c.treat(tenant, treatmentBody(hive, product, "single", 0, "2026-08-01"))
	cursor := c.changes(tenant, "").NextCursor
	hivePath, productPath := tenant+"/hives/"+hive.Id.String(), tenant+"/treatment-products/"+product.Id.String()

	// The treatment register must stay complete.
	c.at("1").fails(http.StatusConflict, "hive_has_treatments", "DELETE", hivePath, nil)
	c.at("1").fails(http.StatusConflict, "product_in_use", "DELETE", productPath, nil)
	c.expect(http.StatusOK, "GET", tenant+"/varroa-counts/"+count.Id.String(), nil, nil)
	if ch := c.changes(tenant, "?cursor="+cursor); len(ch.Deleted) != 0 {
		t.Errorf("a refused deletion was synchronised: %+v", ch.Deleted)
	}

	path := tenant + "/treatments/" + treatment.Id.String()
	c.at("1").expect(http.StatusNoContent, "DELETE", path, nil, nil)
	c.fails(http.StatusNotFound, "not_found", "GET", path, nil)
	c.fails(http.StatusNotFound, "not_found", "GET", path+"/evaluation", nil)
	c.at("1").expect(http.StatusNoContent, "DELETE", productPath, nil, nil)
	c.at("1").expect(http.StatusNoContent, "DELETE", hivePath, nil, nil)
	c.fails(http.StatusNotFound, "not_found", "GET", tenant+"/varroa-counts/"+count.Id.String(), nil)
	var deleted []api.RecordType
	for _, d := range c.changes(tenant, "?cursor="+cursor).Deleted {
		deleted = append(deleted, d.Type)
	}
	if want := []api.RecordType{api.RecordTypeTreatment, api.RecordTypeTreatmentProduct, api.RecordTypeVarroaCount, api.RecordTypeHive}; !reflect.DeepEqual(deleted, want) {
		t.Errorf("got %v, want %v", deleted, want)
	}
}

func TestVarroaStaysInTenant(t *testing.T) {
	e := newEnv(t)
	tenant, olga := e.tenant("Bees", "olga")
	other, otto := e.tenant("Other", "otto")
	hive, product := olga.hive(tenant, "Z006", olga.apiary(tenant, "Garden"), nil), olga.product(tenant, "Acid")
	count, treatment := olga.sample(tenant, hive, "2026-08-01", 3), olga.treat(tenant, treatmentBody(hive, product, "single", 0, "2026-08-01"))
	viewer := e.member(tenant, olga, "vera", api.Viewer)
	for _, path := range []string{
		"/varroa-counts/" + count.Id.String(), "/treatment-products/" + product.Id.String(),
		"/treatments/" + treatment.Id.String(), "/treatments/" + treatment.Id.String() + "/evaluation",
	} {
		otto.fails(http.StatusNotFound, "not_found", "GET", other+path, nil)
		viewer.expect(http.StatusOK, "GET", tenant+path, nil, nil)
	}
	otto.at("1").fails(http.StatusNotFound, "not_found", "DELETE", other+"/treatments/"+treatment.Id.String(), nil)
	viewer.at("1").fails(http.StatusForbidden, "forbidden", "DELETE", tenant+"/treatments/"+treatment.Id.String(), nil)
	viewer.fails(http.StatusForbidden, "forbidden", "POST", tenant+"/treatments", treatmentBody(hive, product, "single", 0, "2026-08-01"))
	if ch := otto.changes(other, ""); len(ch.VarroaCounts)+len(ch.TreatmentProducts)+len(ch.Treatments) != 0 {
		t.Errorf("unexpected changes: %+v", ch)
	}
}

func TestTreatmentEvaluation(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	hive, neighbour, product := c.hive(tenant, "A", apiary, nil), c.hive(tenant, "B", apiary, nil), c.product(tenant, "Acid")
	for day, mites := range map[string]int{"2026-10-01": 5, "2026-07-31": 2, "2026-07-20": 1, "2026-08-05": 3, "2026-09-01": 4, "2027-02-01": 6} {
		c.sample(tenant, hive, day, mites)
	}
	c.sample(tenant, neighbour, "2026-07-31", 99)
	c.treat(tenant, treatmentBody(neighbour, product, "single", 0, "2026-07-25"))
	summer := c.treat(tenant, treatmentBody(hive, product, "repeated", 14, "2026-08-01", "2026-08-09"))
	winter := c.treat(tenant, treatmentBody(hive, product, "single", 14, "2026-12-23"))
	check := func(treatment api.Treatment, want string) {
		t.Helper()
		var ev api.TreatmentEvaluation
		c.expect(http.StatusOK, "GET", tenant+"/treatments/"+treatment.Id.String()+"/evaluation", nil, &ev)
		mites := func(counts []api.VarroaCount) []int {
			var m []int
			for _, count := range counts {
				m = append(m, count.Mites)
			}
			return m
		}
		if got := fmt.Sprint(mites(ev.Before), mites(ev.During), mites(ev.After)); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	check(summer, "[1 2] [3] [4 5]")
	check(winter, "[4 5] [] [6]")
}

func TestTreatmentPhases(t *testing.T) {
	data, err := os.ReadFile("../../api/testcases/treatment-phases.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []struct {
			Name       string
			Treatments []struct {
				StartedAt   time.Time
				EffectUntil *time.Time
			}
			Evaluate int
			Counts   []struct {
				PeriodStart *time.Time
				CountedAt   time.Time
				Phase       phase
			}
		}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) == 0 {
		t.Fatal("no test cases")
	}
	for _, test := range file.Cases {
		t.Run(test.Name, func(t *testing.T) {
			var all []db.Treatment
			for _, tr := range test.Treatments {
				all = append(all, db.Treatment{StartedAt: store.Millis(tr.StartedAt), EffectUntil: store.OptionalMillis(tr.EffectUntil)})
			}
			phases := phasesOf(all[test.Evaluate], all)
			for i, count := range test.Counts {
				if got := phases.of(db.VarroaCount{CountedAt: store.Millis(count.CountedAt), PeriodStart: store.OptionalMillis(count.PeriodStart)}); got != count.Phase {
					t.Errorf("count %d: got %s, want %s", i, got, count.Phase)
				}
			}
		})
	}
}
