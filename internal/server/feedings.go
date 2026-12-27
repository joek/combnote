package server

import (
	"context"
	"reflect"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

func (s *Server) ListFeedings(ctx context.Context, request api.ListFeedingsRequestObject) (api.ListFeedingsResponseObject, error) {
	p := request.Params
	w, err := eventsBefore(p.Cursor, p.Limit, p.From, p.To)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListFeedings(ctx, db.ListFeedingsParams{
		TenantID: request.TenantId.String(), HiveID: optionalID(p.HiveId), FromTime: w.from, ToTime: w.to,
		BeforeTime: w.before.Time, BeforeID: w.before.ID, MaxRows: int64(w.limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListFeedings200JSONResponse{Items: []api.Feeding{}}
	if len(rows) > w.limit {
		rows = rows[:w.limit]
		last := rows[w.limit-1].Feeding
		page.NextCursor = encodeCursor(moment{last.FedAt, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toFeeding(row.Record, row.Feeding))
	}
	return page, nil
}

func (s *Server) GetFeeding(ctx context.Context, request api.GetFeedingRequestObject) (api.GetFeedingResponseObject, error) {
	feeding, err := loadFeeding(ctx, s.store, request.TenantId.String(), request.FeedingId.String())
	if err != nil {
		return nil, err
	}
	return api.GetFeeding200JSONResponse{Body: feeding, Headers: api.GetFeeding200ResponseHeaders{ETag: etag(feeding.Version)}}, nil
}

func (s *Server) CreateFeeding(ctx context.Context, request api.CreateFeedingRequestObject) (api.CreateFeedingResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	feeding, exists, err := createRecord(ctx, s, tenantID, api.RecordTypeFeeding, b.Id, func(q db.Querier, id string) error {
		row, err := checkFeeding(ctx, q, tenantID, id, api.FeedingInput{
			HiveId: b.HiveId, FedAt: b.FedAt, Type: b.Type, Amount: b.Amount, Unit: b.Unit, Notes: b.Notes,
		})
		if err != nil {
			return err
		}
		return q.SaveFeeding(ctx, db.SaveFeedingParams(row))
	}, loadFeeding)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateFeeding200JSONResponse{Body: feeding, Headers: api.CreateFeeding200ResponseHeaders{ETag: etag(feeding.Version)}}, nil
	}
	return api.CreateFeeding201JSONResponse{Body: feeding, Headers: api.CreateFeeding201ResponseHeaders{ETag: etag(feeding.Version)}}, nil
}

func (s *Server) UpdateFeeding(ctx context.Context, request api.UpdateFeedingRequestObject) (api.UpdateFeedingResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.FeedingId.String()
	feeding, err := changeRecord(ctx, s, tenantID, api.RecordTypeFeeding, request.FeedingId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		row, err := checkFeeding(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetFeeding(ctx, db.GetFeedingParams{TenantID: tenantID, ID: id})
		return !reflect.DeepEqual(row, current.Feeding), func() error { return q.SaveFeeding(ctx, db.SaveFeedingParams(row)) }, err
	}, loadFeeding)
	if err != nil {
		return nil, err
	}
	return api.UpdateFeeding200JSONResponse{Body: feeding, Headers: api.UpdateFeeding200ResponseHeaders{ETag: etag(feeding.Version)}}, nil
}

func (s *Server) DeleteFeeding(ctx context.Context, request api.DeleteFeedingRequestObject) (api.DeleteFeedingResponseObject, error) {
	id := request.FeedingId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeFeeding, request.FeedingId, request.Params.IfMatch, func(q db.Querier) error {
		return q.DeleteFeeding(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteFeeding204Response{}, nil
}

func loadFeeding(ctx context.Context, q db.Querier, tenantID, id string) (api.Feeding, error) {
	row, err := q.GetFeeding(ctx, db.GetFeedingParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Feeding{}, notFoundIfNoRows(err)
	}
	return toFeeding(row.Record, row.Feeding), nil
}

// checkFeeding checks the input and returns the content to store.
func checkFeeding(ctx context.Context, q db.Querier, tenantID, id string, in api.FeedingInput) (db.Feeding, error) {
	return db.Feeding{
		ID: id, TenantID: tenantID, HiveID: in.HiveId.String(), FedAt: store.Millis(in.FedAt),
		Type: string(in.Type), Amount: in.Amount, Unit: string(in.Unit), Notes: optionalText(in.Notes),
	}, checkHiveExists(ctx, q, tenantID, in.HiveId)
}

func toFeeding(r db.Record, f db.Feeding) api.Feeding {
	return api.Feeding{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		HiveId: uuid.MustParse(f.HiveID), FedAt: store.Time(f.FedAt),
		Type: api.FeedingType(f.Type), Amount: f.Amount, Unit: api.FeedingUnit(f.Unit), Notes: f.Notes,
	}
}
