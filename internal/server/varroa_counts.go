package server

import (
	"context"
	"reflect"
	"time"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

func (s *Server) ListVarroaCounts(ctx context.Context, request api.ListVarroaCountsRequestObject) (api.ListVarroaCountsResponseObject, error) {
	p := request.Params
	w, err := eventsBefore(p.Cursor, p.Limit, p.From, p.To)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListVarroaCounts(ctx, db.ListVarroaCountsParams{
		TenantID: request.TenantId.String(), HiveID: optionalID(p.HiveId), FromTime: w.from, ToTime: w.to,
		BeforeTime: w.before.Time, BeforeID: w.before.ID, MaxRows: int64(w.limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListVarroaCounts200JSONResponse{Items: []api.VarroaCount{}}
	if len(rows) > w.limit {
		rows = rows[:w.limit]
		last := rows[w.limit-1].VarroaCount
		page.NextCursor = encodeCursor(moment{last.CountedAt, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toVarroaCount(row.Record, row.VarroaCount))
	}
	return page, nil
}

func (s *Server) GetVarroaCount(ctx context.Context, request api.GetVarroaCountRequestObject) (api.GetVarroaCountResponseObject, error) {
	count, err := loadVarroaCount(ctx, s.store, request.TenantId.String(), request.VarroaCountId.String())
	if err != nil {
		return nil, err
	}
	return api.GetVarroaCount200JSONResponse{Body: count, Headers: api.GetVarroaCount200ResponseHeaders{ETag: etag(count.Version)}}, nil
}

func (s *Server) CreateVarroaCount(ctx context.Context, request api.CreateVarroaCountRequestObject) (api.CreateVarroaCountResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	count, exists, err := createRecord(ctx, s, tenantID, api.RecordTypeVarroaCount, b.Id, func(q db.Querier, id string) error {
		row, err := checkVarroaCount(ctx, q, tenantID, id, api.VarroaCountInput{
			HiveId: b.HiveId, Method: b.Method, Mites: b.Mites, CountedAt: b.CountedAt,
			PeriodStart: b.PeriodStart, Bees: b.Bees, Notes: b.Notes,
		})
		if err != nil {
			return err
		}
		return q.SaveVarroaCount(ctx, db.SaveVarroaCountParams(row))
	}, loadVarroaCount)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateVarroaCount200JSONResponse{Body: count, Headers: api.CreateVarroaCount200ResponseHeaders{ETag: etag(count.Version)}}, nil
	}
	return api.CreateVarroaCount201JSONResponse{Body: count, Headers: api.CreateVarroaCount201ResponseHeaders{ETag: etag(count.Version)}}, nil
}

func (s *Server) UpdateVarroaCount(ctx context.Context, request api.UpdateVarroaCountRequestObject) (api.UpdateVarroaCountResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.VarroaCountId.String()
	count, err := changeRecord(ctx, s, tenantID, api.RecordTypeVarroaCount, request.VarroaCountId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		row, err := checkVarroaCount(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetVarroaCount(ctx, db.GetVarroaCountParams{TenantID: tenantID, ID: id})
		return !reflect.DeepEqual(row, current.VarroaCount), func() error { return q.SaveVarroaCount(ctx, db.SaveVarroaCountParams(row)) }, err
	}, loadVarroaCount)
	if err != nil {
		return nil, err
	}
	return api.UpdateVarroaCount200JSONResponse{Body: count, Headers: api.UpdateVarroaCount200ResponseHeaders{ETag: etag(count.Version)}}, nil
}

func (s *Server) DeleteVarroaCount(ctx context.Context, request api.DeleteVarroaCountRequestObject) (api.DeleteVarroaCountResponseObject, error) {
	id := request.VarroaCountId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeVarroaCount, request.VarroaCountId, request.Params.IfMatch, func(q db.Querier) error {
		return q.DeleteVarroaCount(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteVarroaCount204Response{}, nil
}

func loadVarroaCount(ctx context.Context, q db.Querier, tenantID, id string) (api.VarroaCount, error) {
	row, err := q.GetVarroaCount(ctx, db.GetVarroaCountParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.VarroaCount{}, notFoundIfNoRows(err)
	}
	return toVarroaCount(row.Record, row.VarroaCount), nil
}

// checkVarroaCount checks the input and returns the content to store.
func checkVarroaCount(ctx context.Context, q db.Querier, tenantID, id string, in api.VarroaCountInput) (db.VarroaCount, error) {
	var none db.VarroaCount
	if err := checkHiveExists(ctx, q, tenantID, in.HiveId); err != nil {
		return none, err
	}
	row := db.VarroaCount{
		ID: id, TenantID: tenantID, HiveID: in.HiveId.String(), Method: string(in.Method), Mites: int64(in.Mites),
		CountedAt: store.Millis(in.CountedAt), PeriodStart: store.OptionalMillis(in.PeriodStart), Bees: toInt64(in.Bees), Notes: optionalText(in.Notes),
	}
	if in.Method == api.MiteDrop {
		switch {
		case row.PeriodStart == nil:
			return none, invalidField("/periodStart", "required", "Required for mite_drop.")
		case *row.PeriodStart >= row.CountedAt:
			return none, invalidField("/periodStart", "not_before_end", "Must be before countedAt.")
		case row.Bees != nil:
			return none, invalidField("/bees", "not_allowed", "Not allowed for mite_drop.")
		}
		return row, nil
	}
	switch {
	case row.Bees == nil:
		return none, invalidField("/bees", "required", "Required for samples.")
	case row.PeriodStart != nil:
		return none, invalidField("/periodStart", "not_allowed", "Only allowed for mite_drop.")
	}
	return row, nil
}

func toVarroaCount(r db.Record, c db.VarroaCount) api.VarroaCount {
	return api.VarroaCount{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		HiveId: uuid.MustParse(c.HiveID), Method: api.VarroaMethod(c.Method), Mites: int(c.Mites),
		CountedAt: store.Time(c.CountedAt), PeriodStart: store.OptionalTime(c.PeriodStart), Bees: toInt(c.Bees), Notes: c.Notes,
		Result: varroaResult(c),
	}
}

func varroaResult(c db.VarroaCount) *api.VarroaResult {
	if c.PeriodStart != nil {
		days := float64(c.CountedAt-*c.PeriodStart) / float64((24 * time.Hour).Milliseconds())
		return &api.VarroaResult{Value: float64(c.Mites) / days, Unit: api.MitesPerDay}
	}
	return &api.VarroaResult{Value: float64(c.Mites) / float64(*c.Bees) * 100, Unit: api.MitesPer100Bees}
}
