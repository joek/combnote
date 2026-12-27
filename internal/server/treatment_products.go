package server

import (
	"context"
	"net/http"
	"reflect"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

var errProductInUse = newProblem(http.StatusConflict, "product_in_use", "Treatments use this product.")

func (s *Server) ListTreatmentProducts(ctx context.Context, request api.ListTreatmentProductsRequestObject) (api.ListTreatmentProductsResponseObject, error) {
	after, limit, err := pageAfter(request.Params.Cursor, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListTreatmentProducts(ctx, db.ListTreatmentProductsParams{
		TenantID: request.TenantId.String(), AfterName: after.Name, AfterID: after.ID, MaxRows: int64(limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListTreatmentProducts200JSONResponse{Items: []api.TreatmentProduct{}}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1].TreatmentProduct
		page.NextCursor = encodeCursor(position{last.Name, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toTreatmentProduct(row.Record, row.TreatmentProduct))
	}
	return page, nil
}

func (s *Server) GetTreatmentProduct(ctx context.Context, request api.GetTreatmentProductRequestObject) (api.GetTreatmentProductResponseObject, error) {
	product, err := loadTreatmentProduct(ctx, s.store, request.TenantId.String(), request.TreatmentProductId.String())
	if err != nil {
		return nil, err
	}
	return api.GetTreatmentProduct200JSONResponse{Body: product, Headers: api.GetTreatmentProduct200ResponseHeaders{ETag: etag(product.Version)}}, nil
}

func (s *Server) CreateTreatmentProduct(ctx context.Context, request api.CreateTreatmentProductRequestObject) (api.CreateTreatmentProductResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	product, exists, err := createRecord(ctx, s, tenantID, api.RecordTypeTreatmentProduct, b.Id, func(q db.Querier, id string) error {
		row, err := treatmentProductRow(tenantID, id, api.TreatmentProductInput{
			Name: b.Name, ActiveSubstance: b.ActiveSubstance, DefaultWithdrawalDays: b.DefaultWithdrawalDays,
			DefaultEffectDays: b.DefaultEffectDays, Notes: b.Notes,
		})
		if err != nil {
			return err
		}
		return q.SaveTreatmentProduct(ctx, db.SaveTreatmentProductParams(row))
	}, loadTreatmentProduct)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateTreatmentProduct200JSONResponse{Body: product, Headers: api.CreateTreatmentProduct200ResponseHeaders{ETag: etag(product.Version)}}, nil
	}
	return api.CreateTreatmentProduct201JSONResponse{Body: product, Headers: api.CreateTreatmentProduct201ResponseHeaders{ETag: etag(product.Version)}}, nil
}

func (s *Server) UpdateTreatmentProduct(ctx context.Context, request api.UpdateTreatmentProductRequestObject) (api.UpdateTreatmentProductResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.TreatmentProductId.String()
	product, err := changeRecord(ctx, s, tenantID, api.RecordTypeTreatmentProduct, request.TreatmentProductId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		row, err := treatmentProductRow(tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetTreatmentProduct(ctx, db.GetTreatmentProductParams{TenantID: tenantID, ID: id})
		return !reflect.DeepEqual(row, current.TreatmentProduct), func() error { return q.SaveTreatmentProduct(ctx, db.SaveTreatmentProductParams(row)) }, err
	}, loadTreatmentProduct)
	if err != nil {
		return nil, err
	}
	return api.UpdateTreatmentProduct200JSONResponse{Body: product, Headers: api.UpdateTreatmentProduct200ResponseHeaders{ETag: etag(product.Version)}}, nil
}

func (s *Server) DeleteTreatmentProduct(ctx context.Context, request api.DeleteTreatmentProductRequestObject) (api.DeleteTreatmentProductResponseObject, error) {
	id := request.TreatmentProductId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeTreatmentProduct, request.TreatmentProductId, request.Params.IfMatch, func(q db.Querier) error {
		n, err := q.CountTreatmentsWithProduct(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return errProductInUse
		}
		return q.DeleteTreatmentProduct(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteTreatmentProduct204Response{}, nil
}

func loadTreatmentProduct(ctx context.Context, q db.Querier, tenantID, id string) (api.TreatmentProduct, error) {
	row, err := q.GetTreatmentProduct(ctx, db.GetTreatmentProductParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.TreatmentProduct{}, notFoundIfNoRows(err)
	}
	return toTreatmentProduct(row.Record, row.TreatmentProduct), nil
}

// treatmentProductRow checks the input and returns the content to store.
func treatmentProductRow(tenantID, id string, in api.TreatmentProductInput) (db.TreatmentProduct, error) {
	name, err := requiredText("/name", in.Name)
	return db.TreatmentProduct{
		ID: id, TenantID: tenantID, Name: name, ActiveSubstance: optionalText(in.ActiveSubstance),
		DefaultWithdrawalDays: int64(in.DefaultWithdrawalDays), DefaultEffectDays: int64(in.DefaultEffectDays), Notes: optionalText(in.Notes),
	}, err
}

func toTreatmentProduct(r db.Record, p db.TreatmentProduct) api.TreatmentProduct {
	return api.TreatmentProduct{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		Name: p.Name, ActiveSubstance: p.ActiveSubstance, DefaultWithdrawalDays: int(p.DefaultWithdrawalDays),
		DefaultEffectDays: int(p.DefaultEffectDays), Notes: p.Notes,
	}
}
