package server

import (
	"context"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store/db"
)

var (
	errBadCursor  = newProblem(http.StatusBadRequest, "bad_cursor", "The cursor is invalid.")
	errCursorGone = newProblem(http.StatusGone, "cursor_gone", "The cursor is no longer valid. Load all records again.")
)

func (s *Server) ListChanges(ctx context.Context, request api.ListChangesRequestObject) (api.ListChangesResponseObject, error) {
	tenantID, limit, after := request.TenantId.String(), defaultLimit, int64(0)
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
	}
	if request.Params.Cursor != nil {
		var err error
		if after, err = strconv.ParseInt(*request.Params.Cursor, 10, 64); err != nil || after < 0 {
			return nil, errBadCursor
		}
	}
	// The spec requires all lists, also empty ones.
	changes := api.ListChanges200JSONResponse{
		Apiaries: []api.Apiary{}, Hives: []api.Hive{}, Tags: []api.Tag{}, Queens: []api.Queen{}, Inspections: []api.Inspection{},
		VarroaCounts: []api.VarroaCount{}, TreatmentProducts: []api.TreatmentProduct{}, Treatments: []api.Treatment{},
		Feedings: []api.Feeding{}, Harvests: []api.Harvest{}, Tasks: []api.Task{}, Photos: []api.Photo{}, Deleted: []api.DeletedRecord{},
	}
	err := s.store.InReadTx(ctx, func(q db.Querier) error {
		latest, err := q.GetLatestChange(ctx, tenantID)
		if err != nil {
			return notFoundIfNoRows(err)
		}
		if after > latest {
			return errCursorGone // the database was restored from an older backup
		}
		records, err := q.ListChangedRecords(ctx, db.ListChangedRecordsParams{TenantID: tenantID, AfterSeq: after, MaxRows: int64(limit) + 1})
		if err != nil {
			return err
		}
		if len(records) > limit {
			records, changes.HasMore = records[:limit], true
		}
		ids := map[api.RecordType][]string{}
		for _, r := range records {
			after = r.ChangeSeq
			kind := api.RecordType(r.Type)
			switch {
			case !r.Deleted:
				ids[kind] = append(ids[kind], r.ID)
			case request.Params.Cursor != nil: // a new client has nothing to delete
				changes.Deleted = append(changes.Deleted, api.DeletedRecord{Type: kind, Id: uuid.MustParse(r.ID)})
			}
		}
		changes.NextCursor = strconv.FormatInt(after, 10)
		return loadChanged(ctx, q, tenantID, ids, &changes)
	})
	if err != nil {
		return nil, err
	}
	return changes, nil
}

func loadChanged(ctx context.Context, q db.Querier, tenantID string, ids map[api.RecordType][]string, changes *api.ListChanges200JSONResponse) error {
	apiaries, err := q.ListApiariesByID(ctx, db.ListApiariesByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeApiary]})
	if err != nil {
		return err
	}
	for _, row := range apiaries {
		changes.Apiaries = append(changes.Apiaries, toApiary(row.Record, row.Apiary))
	}
	hives, err := q.ListHivesByID(ctx, db.ListHivesByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeHive]})
	if err != nil {
		return err
	}
	rows := make([]db.GetHiveRow, len(hives))
	for i, row := range hives {
		rows[i] = db.GetHiveRow(row)
	}
	if changes.Hives, err = toHives(ctx, q, rows); err != nil {
		return err
	}
	inspections, err := q.ListInspectionsByID(ctx, db.ListInspectionsByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeInspection]})
	if err != nil {
		return err
	}
	for _, row := range inspections {
		changes.Inspections = append(changes.Inspections, toInspection(row.Record, row.Inspection))
	}
	counts, err := q.ListVarroaCountsByID(ctx, db.ListVarroaCountsByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeVarroaCount]})
	if err != nil {
		return err
	}
	for _, row := range counts {
		changes.VarroaCounts = append(changes.VarroaCounts, toVarroaCount(row.Record, row.VarroaCount))
	}
	products, err := q.ListTreatmentProductsByID(ctx, db.ListTreatmentProductsByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeTreatmentProduct]})
	if err != nil {
		return err
	}
	for _, row := range products {
		changes.TreatmentProducts = append(changes.TreatmentProducts, toTreatmentProduct(row.Record, row.TreatmentProduct))
	}
	treatments, err := q.ListTreatmentsByID(ctx, db.ListTreatmentsByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeTreatment]})
	if err != nil {
		return err
	}
	treatmentRows := make([]db.GetTreatmentRow, len(treatments))
	for i, row := range treatments {
		treatmentRows[i] = db.GetTreatmentRow(row)
	}
	tags, err := q.ListTagsByID(ctx, db.ListTagsByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeTag]})
	if err != nil {
		return err
	}
	for _, row := range tags {
		changes.Tags = append(changes.Tags, toTag(row.Record, row.Tag))
	}
	queens, err := q.ListQueensByID(ctx, db.ListQueensByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeQueen]})
	if err != nil {
		return err
	}
	for _, row := range queens {
		changes.Queens = append(changes.Queens, toQueen(row.Record, row.Queen))
	}
	feedings, err := q.ListFeedingsByID(ctx, db.ListFeedingsByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeFeeding]})
	if err != nil {
		return err
	}
	for _, row := range feedings {
		changes.Feedings = append(changes.Feedings, toFeeding(row.Record, row.Feeding))
	}
	harvests, err := q.ListHarvestsByID(ctx, db.ListHarvestsByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeHarvest]})
	if err != nil {
		return err
	}
	for _, row := range harvests {
		changes.Harvests = append(changes.Harvests, toHarvest(row.Record, row.Harvest))
	}
	tasks, err := q.ListTasksByID(ctx, db.ListTasksByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypeTask]})
	if err != nil {
		return err
	}
	for _, row := range tasks {
		changes.Tasks = append(changes.Tasks, toTask(row.Record, row.Task))
	}
	photos, err := q.ListPhotosByID(ctx, db.ListPhotosByIDParams{TenantID: tenantID, Ids: ids[api.RecordTypePhoto]})
	if err != nil {
		return err
	}
	for _, row := range photos {
		changes.Photos = append(changes.Photos, toPhoto(row.Record, row.Photo))
	}
	changes.Treatments, err = toTreatments(ctx, q, treatmentRows)
	return err
}
