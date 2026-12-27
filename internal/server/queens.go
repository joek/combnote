package server

import (
	"context"
	"reflect"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

func (s *Server) ListQueens(ctx context.Context, request api.ListQueensRequestObject) (api.ListQueensResponseObject, error) {
	p := request.Params
	w, err := eventsBefore(p.Cursor, p.Limit, nil, nil)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListQueens(ctx, db.ListQueensParams{
		TenantID: request.TenantId.String(), HiveID: optionalID(p.HiveId),
		BeforeTime: w.before.Time, BeforeID: w.before.ID, MaxRows: int64(w.limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListQueens200JSONResponse{Items: []api.Queen{}}
	if len(rows) > w.limit {
		rows = rows[:w.limit]
		last := rows[w.limit-1].Record
		page.NextCursor = encodeCursor(moment{last.CreatedAt, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toQueen(row.Record, row.Queen))
	}
	return page, nil
}

func (s *Server) GetQueen(ctx context.Context, request api.GetQueenRequestObject) (api.GetQueenResponseObject, error) {
	queen, err := loadQueen(ctx, s.store, request.TenantId.String(), request.QueenId.String())
	if err != nil {
		return nil, err
	}
	return api.GetQueen200JSONResponse{Body: queen, Headers: api.GetQueen200ResponseHeaders{ETag: etag(queen.Version)}}, nil
}

func (s *Server) CreateQueen(ctx context.Context, request api.CreateQueenRequestObject) (api.CreateQueenResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	queen, exists, err := createRecord(ctx, s, tenantID, api.RecordTypeQueen, b.Id, func(q db.Querier, id string) error {
		row, err := checkQueen(ctx, q, tenantID, id, api.QueenInput{
			HiveId: b.HiveId, Year: b.Year, MarkColor: b.MarkColor, MarkNumber: b.MarkNumber, StudbookNumber: b.StudbookNumber,
			Origin: b.Origin, IntroducedAt: b.IntroducedAt, EndedAt: b.EndedAt, Notes: b.Notes,
		})
		if err != nil {
			return err
		}
		return q.SaveQueen(ctx, db.SaveQueenParams(row))
	}, loadQueen)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateQueen200JSONResponse{Body: queen, Headers: api.CreateQueen200ResponseHeaders{ETag: etag(queen.Version)}}, nil
	}
	return api.CreateQueen201JSONResponse{Body: queen, Headers: api.CreateQueen201ResponseHeaders{ETag: etag(queen.Version)}}, nil
}

func (s *Server) UpdateQueen(ctx context.Context, request api.UpdateQueenRequestObject) (api.UpdateQueenResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.QueenId.String()
	queen, err := changeRecord(ctx, s, tenantID, api.RecordTypeQueen, request.QueenId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		row, err := checkQueen(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetQueen(ctx, db.GetQueenParams{TenantID: tenantID, ID: id})
		return !reflect.DeepEqual(row, current.Queen), func() error { return q.SaveQueen(ctx, db.SaveQueenParams(row)) }, err
	}, loadQueen)
	if err != nil {
		return nil, err
	}
	return api.UpdateQueen200JSONResponse{Body: queen, Headers: api.UpdateQueen200ResponseHeaders{ETag: etag(queen.Version)}}, nil
}

func (s *Server) DeleteQueen(ctx context.Context, request api.DeleteQueenRequestObject) (api.DeleteQueenResponseObject, error) {
	id := request.QueenId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeQueen, request.QueenId, request.Params.IfMatch, func(q db.Querier) error {
		return q.DeleteQueen(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteQueen204Response{}, nil
}

func loadQueen(ctx context.Context, q db.Querier, tenantID, id string) (api.Queen, error) {
	row, err := q.GetQueen(ctx, db.GetQueenParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Queen{}, notFoundIfNoRows(err)
	}
	return toQueen(row.Record, row.Queen), nil
}

// checkQueen checks the input and returns the content to store. A hive may have
// several queens, because mother and daughter sometimes live side by side.
func checkQueen(ctx context.Context, q db.Querier, tenantID, id string, in api.QueenInput) (db.Queen, error) {
	if in.HiveId != nil {
		if err := checkHiveExists(ctx, q, tenantID, *in.HiveId); err != nil {
			return db.Queen{}, err
		}
	}
	if in.IntroducedAt != nil && in.EndedAt != nil && in.EndedAt.Before(*in.IntroducedAt) {
		return db.Queen{}, invalidField("/endedAt", "before_start", "Must not be before introducedAt.")
	}
	return db.Queen{
		ID: id, TenantID: tenantID, HiveID: optionalID(in.HiveId), Year: toInt64(in.Year), MarkColor: (*string)(in.MarkColor),
		MarkNumber: optionalText(in.MarkNumber), StudbookNumber: optionalText(in.StudbookNumber), Origin: optionalText(in.Origin),
		IntroducedAt: store.OptionalMillis(in.IntroducedAt), EndedAt: store.OptionalMillis(in.EndedAt), Notes: optionalText(in.Notes),
	}, nil
}

func toQueen(r db.Record, u db.Queen) api.Queen {
	return api.Queen{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		HiveId: toOptionalID(u.HiveID), Year: toInt(u.Year), MarkColor: (*api.QueenMarkColor)(u.MarkColor),
		MarkNumber: u.MarkNumber, StudbookNumber: u.StudbookNumber, Origin: u.Origin,
		IntroducedAt: store.OptionalTime(u.IntroducedAt), EndedAt: store.OptionalTime(u.EndedAt), Notes: u.Notes,
	}
}
