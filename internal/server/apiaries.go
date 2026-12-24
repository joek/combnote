package server

import (
	"context"
	"net/http"
	"reflect"

	"github.com/google/uuid"

	"beekeeper/internal/api"
	"beekeeper/internal/store"
	"beekeeper/internal/store/db"
)

var errApiaryInUse = newProblem(http.StatusConflict, "apiary_in_use", "Hives are or were placed in this apiary.")

func (s *Server) ListApiaries(ctx context.Context, request api.ListApiariesRequestObject) (api.ListApiariesResponseObject, error) {
	after, limit, err := pageAfter(request.Params.Cursor, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListApiaries(ctx, db.ListApiariesParams{
		TenantID: request.TenantId.String(), AfterName: after.Name, AfterID: after.ID, MaxRows: int64(limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListApiaries200JSONResponse{Items: []api.Apiary{}}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1].Apiary
		page.NextCursor = encodeCursor(position{last.Name, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toApiary(row.Record, row.Apiary))
	}
	return page, nil
}

func (s *Server) GetApiary(ctx context.Context, request api.GetApiaryRequestObject) (api.GetApiaryResponseObject, error) {
	apiary, err := loadApiary(ctx, s.store, request.TenantId.String(), request.ApiaryId.String())
	if err != nil {
		return nil, err
	}
	return api.GetApiary200JSONResponse{Body: apiary, Headers: api.GetApiary200ResponseHeaders{ETag: etag(apiary.Version)}}, nil
}

func (s *Server) CreateApiary(ctx context.Context, request api.CreateApiaryRequestObject) (api.CreateApiaryResponseObject, error) {
	tenantID, body := request.TenantId.String(), request.Body
	var apiary api.Apiary
	var exists bool
	err := s.store.InTx(ctx, func(q db.Querier) error {
		var id string
		var err error
		if id, exists, err = s.addRecord(ctx, q, tenantID, api.RecordTypeApiary, body.Id); err != nil {
			return err
		}
		if !exists {
			row, err := apiaryRow(tenantID, id, api.ApiaryInput{
				Name: body.Name, Address: body.Address, Latitude: body.Latitude, Longitude: body.Longitude, Notes: body.Notes,
			})
			if err != nil {
				return err
			}
			if err := q.CreateApiary(ctx, db.CreateApiaryParams(row)); err != nil {
				return err
			}
		}
		apiary, err = loadApiary(ctx, q, tenantID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateApiary200JSONResponse{Body: apiary, Headers: api.CreateApiary200ResponseHeaders{ETag: etag(apiary.Version)}}, nil
	}
	return api.CreateApiary201JSONResponse{Body: apiary, Headers: api.CreateApiary201ResponseHeaders{ETag: etag(apiary.Version)}}, nil
}

func (s *Server) UpdateApiary(ctx context.Context, request api.UpdateApiaryRequestObject) (api.UpdateApiaryResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.ApiaryId.String()
	row, err := apiaryRow(tenantID, id, *request.Body)
	if err != nil {
		return nil, err
	}
	var apiary api.Apiary
	err = s.store.InTx(ctx, func(q db.Querier) error {
		current, err := q.GetApiary(ctx, db.GetApiaryParams{TenantID: tenantID, ID: id})
		if err != nil {
			return notFoundIfNoRows(err)
		}
		changed := !reflect.DeepEqual(row, current.Apiary)
		if err := s.updateRecord(ctx, q, current.Record, request.Params.IfMatch, changed); err != nil {
			return err
		}
		if changed {
			if err := q.UpdateApiary(ctx, db.UpdateApiaryParams{
				ID: id, Name: row.Name, Address: row.Address, Latitude: row.Latitude, Longitude: row.Longitude, Notes: row.Notes,
			}); err != nil {
				return err
			}
		}
		apiary, err = loadApiary(ctx, q, tenantID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.UpdateApiary200JSONResponse{Body: apiary, Headers: api.UpdateApiary200ResponseHeaders{ETag: etag(apiary.Version)}}, nil
}

func (s *Server) DeleteApiary(ctx context.Context, request api.DeleteApiaryRequestObject) (api.DeleteApiaryResponseObject, error) {
	id := request.ApiaryId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeApiary, request.ApiaryId, request.Params.IfMatch, func(q db.Querier) error {
		n, err := q.CountPlacementsInApiary(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return errApiaryInUse
		}
		return q.DeleteApiary(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteApiary204Response{}, nil
}

// apiaryRow checks the input and returns the content to store.
func apiaryRow(tenantID, id string, in api.ApiaryInput) (db.Apiary, error) {
	name, err := requiredText("/name", in.Name)
	if err != nil {
		return db.Apiary{}, err
	}
	if in.Latitude != nil && in.Longitude == nil {
		return db.Apiary{}, invalidField("/longitude", "required", "Required together with latitude.")
	}
	if in.Longitude != nil && in.Latitude == nil {
		return db.Apiary{}, invalidField("/latitude", "required", "Required together with longitude.")
	}
	return db.Apiary{
		ID: id, TenantID: tenantID, Name: name, Address: optionalText(in.Address),
		Latitude: in.Latitude, Longitude: in.Longitude, Notes: optionalText(in.Notes),
	}, nil
}

func loadApiary(ctx context.Context, q db.Querier, tenantID, id string) (api.Apiary, error) {
	row, err := q.GetApiary(ctx, db.GetApiaryParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Apiary{}, notFoundIfNoRows(err)
	}
	return toApiary(row.Record, row.Apiary), nil
}

func toApiary(r db.Record, a db.Apiary) api.Apiary {
	return api.Apiary{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		Name: a.Name, Address: a.Address, Latitude: a.Latitude, Longitude: a.Longitude, Notes: a.Notes,
	}
}
