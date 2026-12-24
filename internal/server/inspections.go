package server

import (
	"context"
	"reflect"
	"slices"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"beekeeper/internal/api"
	"beekeeper/internal/store"
	"beekeeper/internal/store/db"
)

func (s *Server) ListInspections(ctx context.Context, request api.ListInspectionsRequestObject) (api.ListInspectionsResponseObject, error) {
	p := request.Params
	w, err := eventsBefore(p.Cursor, p.Limit, p.From, p.To)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListInspections(ctx, db.ListInspectionsParams{
		TenantID: request.TenantId.String(), HiveID: optionalID(p.HiveId), FromTime: w.from, ToTime: w.to,
		BeforeTime: w.before.Time, BeforeID: w.before.ID, MaxRows: int64(w.limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListInspections200JSONResponse{Items: []api.Inspection{}}
	if len(rows) > w.limit {
		rows = rows[:w.limit]
		last := rows[w.limit-1].Inspection
		page.NextCursor = encodeCursor(moment{last.InspectedAt, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toInspection(row.Record, row.Inspection))
	}
	return page, nil
}

func (s *Server) GetInspection(ctx context.Context, request api.GetInspectionRequestObject) (api.GetInspectionResponseObject, error) {
	inspection, err := loadInspection(ctx, s.store, request.TenantId.String(), request.InspectionId.String())
	if err != nil {
		return nil, err
	}
	return api.GetInspection200JSONResponse{Body: inspection, Headers: api.GetInspection200ResponseHeaders{ETag: etag(inspection.Version)}}, nil
}

func (s *Server) CreateInspection(ctx context.Context, request api.CreateInspectionRequestObject) (api.CreateInspectionResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	var inspection api.Inspection
	var exists bool
	err := s.store.InTx(ctx, func(q db.Querier) error {
		var id string
		var err error
		if id, exists, err = s.addRecord(ctx, q, tenantID, api.RecordTypeInspection, b.Id); err != nil {
			return err
		}
		if !exists {
			row, err := checkInspection(ctx, q, tenantID, id, api.InspectionInput{
				HiveId: b.HiveId, InspectedAt: b.InspectedAt, QueenSeen: b.QueenSeen,
				Eggs: b.Eggs, OpenBrood: b.OpenBrood, CappedBrood: b.CappedBrood,
				BroodSection: b.BroodSection, HoneySection: b.HoneySection,
				SwarmCells: b.SwarmCells, SwarmCellsRemoved: b.SwarmCellsRemoved,
				Strength: b.Strength, CombCalmness: b.CombCalmness, Gentleness: b.Gentleness,
				Weather: b.Weather, TemperatureC: b.TemperatureC, DroneBroodCut: b.DroneBroodCut,
				HiveWeightKg: b.HiveWeightKg, Notes: b.Notes,
			})
			if err != nil {
				return err
			}
			if err := q.SaveInspection(ctx, db.SaveInspectionParams(row)); err != nil {
				return err
			}
			if err := renumberHives(ctx, q, tenantID, row); err != nil {
				return err
			}
		}
		inspection, err = loadInspection(ctx, q, tenantID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateInspection200JSONResponse{Body: inspection, Headers: api.CreateInspection200ResponseHeaders{ETag: etag(inspection.Version)}}, nil
	}
	return api.CreateInspection201JSONResponse{Body: inspection, Headers: api.CreateInspection201ResponseHeaders{ETag: etag(inspection.Version)}}, nil
}

func (s *Server) UpdateInspection(ctx context.Context, request api.UpdateInspectionRequestObject) (api.UpdateInspectionResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.InspectionId.String()
	var inspection api.Inspection
	err := s.store.InTx(ctx, func(q db.Querier) error {
		current, err := q.GetInspection(ctx, db.GetInspectionParams{TenantID: tenantID, ID: id})
		if err != nil {
			return notFoundIfNoRows(err)
		}
		row, err := checkInspection(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return err
		}
		changed := !reflect.DeepEqual(row, current.Inspection)
		if err := s.updateRecord(ctx, q, current.Record, request.Params.IfMatch, changed); err != nil {
			return err
		}
		if changed {
			if err := q.SaveInspection(ctx, db.SaveInspectionParams(row)); err != nil {
				return err
			}
			if err := renumberHives(ctx, q, tenantID, current.Inspection, row); err != nil {
				return err
			}
		}
		inspection, err = loadInspection(ctx, q, tenantID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.UpdateInspection200JSONResponse{Body: inspection, Headers: api.UpdateInspection200ResponseHeaders{ETag: etag(inspection.Version)}}, nil
}

func (s *Server) DeleteInspection(ctx context.Context, request api.DeleteInspectionRequestObject) (api.DeleteInspectionResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.InspectionId.String()
	err := s.deleteRecord(ctx, tenantID, api.RecordTypeInspection, request.InspectionId, request.Params.IfMatch, func(q db.Querier) error {
		current, err := q.GetInspection(ctx, db.GetInspectionParams{TenantID: tenantID, ID: id})
		if err != nil {
			return err
		}
		if err := q.DeleteInspection(ctx, id); err != nil {
			return err
		}
		return renumberHives(ctx, q, tenantID, current.Inspection)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteInspection204Response{}, nil
}

// deleteInspectionsOf deletes all inspections of a hive that is being deleted.
func (s *Server) deleteInspectionsOf(ctx context.Context, q db.Querier, hiveID string) error {
	records, err := q.ListInspectionRecordsOfHive(ctx, hiveID)
	if err != nil {
		return err
	}
	for _, record := range records {
		if err := q.DeleteInspection(ctx, record.ID); err != nil {
			return err
		}
		if err := s.touch(ctx, q, record, true); err != nil {
			return err
		}
	}
	return nil
}

// renumberHives sends the hives whose layers and frames are affected by the
// inspections to offline clients again. The hives themselves have not been edited,
// so their versions stay the same.
func renumberHives(ctx context.Context, q db.Querier, tenantID string, inspections ...db.Inspection) error {
	done := map[string]bool{}
	for _, i := range inspections {
		if done[i.HiveID] || !i.HasBroodSection && !i.HasHoneySection {
			continue
		}
		done[i.HiveID] = true
		seq, err := q.NextChange(ctx, tenantID)
		if err != nil {
			return err
		}
		if err := q.RenumberRecord(ctx, db.RenumberRecordParams{ChangeSeq: seq, ID: i.HiveID}); err != nil {
			return err
		}
	}
	return nil
}

// checkInspection checks the input and returns the content to store.
func checkInspection(ctx context.Context, q db.Querier, tenantID, id string, in api.InspectionInput) (db.Inspection, error) {
	if err := checkHiveExists(ctx, q, tenantID, in.HiveId); err != nil {
		return db.Inspection{}, err
	}
	row := db.Inspection{
		ID: id, TenantID: tenantID, HiveID: in.HiveId.String(), InspectedAt: store.Millis(in.InspectedAt), QueenSeen: in.QueenSeen,
		Eggs: in.Eggs, OpenBrood: in.OpenBrood, CappedBrood: in.CappedBrood,
		SwarmCells: (*string)(in.SwarmCells), SwarmCellsRemoved: in.SwarmCellsRemoved,
		Strength: in.Strength, CombCalmness: in.CombCalmness, Gentleness: in.Gentleness,
		Weather: optionalText(in.Weather), TemperatureC: in.TemperatureC, DroneBroodCut: in.DroneBroodCut,
		HiveWeightKg: in.HiveWeightKg, Notes: optionalText(in.Notes),
	}
	if b := in.BroodSection; b != nil {
		row.BroodLayersAdded, row.BroodFoundationAdded, row.BroodDrawnAdded = toInt64(b.LayersAdded), toInt64(b.FoundationFramesAdded), toInt64(b.DrawnFramesAdded)
		row.BroodBroodAdded, row.BroodFoodAdded = toInt64(b.BroodFramesAdded), toInt64(b.FoodFramesAdded)
		row.BroodDeviationReason = optionalText(b.DeviationReason)
		// An empty entry says nothing, so it is treated as missing.
		row.HasBroodSection = row.BroodDeviationReason != nil || anySet(row.BroodLayersAdded, row.BroodFoundationAdded, row.BroodDrawnAdded, row.BroodBroodAdded, row.BroodFoodAdded)
	}
	if h := in.HoneySection; h != nil {
		row.HoneyLayersAdded, row.HoneyFoundationAdded, row.HoneyDrawnAdded = toInt64(h.LayersAdded), toInt64(h.FoundationFramesAdded), toInt64(h.DrawnFramesAdded)
		row.HoneyHoneyAdded = toInt64(h.HoneyFramesAdded)
		row.HoneyDeviationReason = optionalText(h.DeviationReason)
		row.HasHoneySection = row.HoneyDeviationReason != nil || anySet(row.HoneyLayersAdded, row.HoneyFoundationAdded, row.HoneyDrawnAdded, row.HoneyHoneyAdded)
	}
	return row, nil
}

func checkHiveExists(ctx context.Context, q db.Querier, tenantID string, id openapi_types.UUID) error {
	_, err := q.GetHive(ctx, db.GetHiveParams{TenantID: tenantID, ID: id.String()})
	if isNoRows(err) {
		return invalidField("/hiveId", "not_found", "There is no such hive.")
	}
	return err
}

func loadInspection(ctx context.Context, q db.Querier, tenantID, id string) (api.Inspection, error) {
	row, err := q.GetInspection(ctx, db.GetInspectionParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Inspection{}, notFoundIfNoRows(err)
	}
	return toInspection(row.Record, row.Inspection), nil
}

func toInspection(r db.Record, i db.Inspection) api.Inspection {
	out := api.Inspection{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		HiveId: uuid.MustParse(i.HiveID), InspectedAt: store.Time(i.InspectedAt), QueenSeen: i.QueenSeen,
		Eggs: i.Eggs, OpenBrood: i.OpenBrood, CappedBrood: i.CappedBrood,
		SwarmCells: (*api.SwarmCells)(i.SwarmCells), SwarmCellsRemoved: i.SwarmCellsRemoved,
		Strength: i.Strength, CombCalmness: i.CombCalmness, Gentleness: i.Gentleness,
		Weather: i.Weather, TemperatureC: i.TemperatureC, DroneBroodCut: i.DroneBroodCut,
		HiveWeightKg: i.HiveWeightKg, Notes: i.Notes,
	}
	if i.HasBroodSection {
		out.BroodSection = &api.BroodSectionChange{
			LayersAdded: toInt(i.BroodLayersAdded), FoundationFramesAdded: toInt(i.BroodFoundationAdded), DrawnFramesAdded: toInt(i.BroodDrawnAdded),
			BroodFramesAdded: toInt(i.BroodBroodAdded), FoodFramesAdded: toInt(i.BroodFoodAdded), DeviationReason: i.BroodDeviationReason,
		}
	}
	if i.HasHoneySection {
		out.HoneySection = &api.HoneySectionChange{
			LayersAdded: toInt(i.HoneyLayersAdded), FoundationFramesAdded: toInt(i.HoneyFoundationAdded), DrawnFramesAdded: toInt(i.HoneyDrawnAdded),
			HoneyFramesAdded: toInt(i.HoneyHoneyAdded), DeviationReason: i.HoneyDeviationReason,
		}
	}
	return out
}

func anySet(values ...*int64) bool {
	return slices.ContainsFunc(values, func(v *int64) bool { return v != nil })
}

func toInt64(v *int) *int64 {
	if v == nil {
		return nil
	}
	return new(int64(*v))
}

func toInt(v *int64) *int {
	if v == nil {
		return nil
	}
	return new(int(*v))
}
