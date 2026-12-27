package server

import (
	"context"
	"reflect"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

func (s *Server) ListHarvests(ctx context.Context, request api.ListHarvestsRequestObject) (api.ListHarvestsResponseObject, error) {
	p := request.Params
	w, err := eventsBefore(p.Cursor, p.Limit, p.From, p.To)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListHarvests(ctx, db.ListHarvestsParams{
		TenantID: request.TenantId.String(), HiveID: optionalID(p.HiveId), FromTime: w.from, ToTime: w.to,
		BeforeTime: w.before.Time, BeforeID: w.before.ID, MaxRows: int64(w.limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListHarvests200JSONResponse{Items: []api.Harvest{}}
	if len(rows) > w.limit {
		rows = rows[:w.limit]
		last := rows[w.limit-1].Harvest
		page.NextCursor = encodeCursor(moment{last.HarvestedAt, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toHarvest(row.Record, row.Harvest))
	}
	return page, nil
}

func (s *Server) GetHarvest(ctx context.Context, request api.GetHarvestRequestObject) (api.GetHarvestResponseObject, error) {
	harvest, err := loadHarvest(ctx, s.store, request.TenantId.String(), request.HarvestId.String())
	if err != nil {
		return nil, err
	}
	return api.GetHarvest200JSONResponse{Body: harvest, Headers: api.GetHarvest200ResponseHeaders{ETag: etag(harvest.Version)}}, nil
}

func (s *Server) CreateHarvest(ctx context.Context, request api.CreateHarvestRequestObject) (api.CreateHarvestResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	harvest, exists, err := createRecord(ctx, s, tenantID, api.RecordTypeHarvest, b.Id, func(q db.Querier, id string) error {
		row, err := checkHarvest(ctx, q, tenantID, id, api.HarvestInput{
			HiveId: b.HiveId, HarvestedAt: b.HarvestedAt, WeightKg: b.WeightKg, HoneyType: b.HoneyType,
			WaterContentPercent: b.WaterContentPercent, Notes: b.Notes,
		})
		if err != nil {
			return err
		}
		return q.SaveHarvest(ctx, db.SaveHarvestParams(row))
	}, loadHarvest)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateHarvest200JSONResponse{Body: harvest, Headers: api.CreateHarvest200ResponseHeaders{ETag: etag(harvest.Version)}}, nil
	}
	return api.CreateHarvest201JSONResponse{Body: harvest, Headers: api.CreateHarvest201ResponseHeaders{ETag: etag(harvest.Version)}}, nil
}

func (s *Server) UpdateHarvest(ctx context.Context, request api.UpdateHarvestRequestObject) (api.UpdateHarvestResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.HarvestId.String()
	harvest, err := changeRecord(ctx, s, tenantID, api.RecordTypeHarvest, request.HarvestId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		row, err := checkHarvest(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetHarvest(ctx, db.GetHarvestParams{TenantID: tenantID, ID: id})
		return !reflect.DeepEqual(row, current.Harvest), func() error { return q.SaveHarvest(ctx, db.SaveHarvestParams(row)) }, err
	}, loadHarvest)
	if err != nil {
		return nil, err
	}
	return api.UpdateHarvest200JSONResponse{Body: harvest, Headers: api.UpdateHarvest200ResponseHeaders{ETag: etag(harvest.Version)}}, nil
}

func (s *Server) DeleteHarvest(ctx context.Context, request api.DeleteHarvestRequestObject) (api.DeleteHarvestResponseObject, error) {
	id := request.HarvestId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeHarvest, request.HarvestId, request.Params.IfMatch, func(q db.Querier) error {
		return q.DeleteHarvest(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteHarvest204Response{}, nil
}

func loadHarvest(ctx context.Context, q db.Querier, tenantID, id string) (api.Harvest, error) {
	row, err := q.GetHarvest(ctx, db.GetHarvestParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Harvest{}, notFoundIfNoRows(err)
	}
	return toHarvest(row.Record, row.Harvest), nil
}

// checkHarvest checks the input and returns the content to store.
func checkHarvest(ctx context.Context, q db.Querier, tenantID, id string, in api.HarvestInput) (db.Harvest, error) {
	return db.Harvest{
		ID: id, TenantID: tenantID, HiveID: in.HiveId.String(), HarvestedAt: store.Millis(in.HarvestedAt),
		WeightKg: in.WeightKg, HoneyType: optionalText(in.HoneyType), WaterContentPercent: in.WaterContentPercent, Notes: optionalText(in.Notes),
	}, checkHiveExists(ctx, q, tenantID, in.HiveId)
}

func toHarvest(r db.Record, h db.Harvest) api.Harvest {
	return api.Harvest{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		HiveId: uuid.MustParse(h.HiveID), HarvestedAt: store.Time(h.HarvestedAt),
		WeightKg: h.WeightKg, HoneyType: h.HoneyType, WaterContentPercent: h.WaterContentPercent, Notes: h.Notes,
	}
}
