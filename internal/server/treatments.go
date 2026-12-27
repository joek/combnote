package server

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

// treatmentContent is a treatment as stored, without the fields common to all records.
type treatmentContent struct {
	row          db.Treatment
	applications []db.TreatmentApplication // ordered by time
}

func (s *Server) ListTreatments(ctx context.Context, request api.ListTreatmentsRequestObject) (api.ListTreatmentsResponseObject, error) {
	p := request.Params
	w, err := eventsBefore(p.Cursor, p.Limit, p.From, p.To)
	if err != nil {
		return nil, err
	}
	page := api.ListTreatments200JSONResponse{}
	err = s.store.InReadTx(ctx, func(q db.Querier) error {
		rows, err := q.ListTreatments(ctx, db.ListTreatmentsParams{
			TenantID: request.TenantId.String(), HiveID: optionalID(p.HiveId), FromTime: w.from, ToTime: w.to,
			BeforeTime: w.before.Time, BeforeID: w.before.ID, MaxRows: int64(w.limit) + 1,
		})
		if err != nil {
			return err
		}
		if len(rows) > w.limit {
			rows = rows[:w.limit]
			last := rows[w.limit-1].Treatment
			page.NextCursor = encodeCursor(moment{last.StartedAt, last.ID})
		}
		all := make([]db.GetTreatmentRow, len(rows))
		for i, row := range rows {
			all[i] = db.GetTreatmentRow(row)
		}
		page.Items, err = toTreatments(ctx, q, all)
		return err
	})
	if err != nil {
		return nil, err
	}
	return page, nil
}

func (s *Server) GetTreatment(ctx context.Context, request api.GetTreatmentRequestObject) (api.GetTreatmentResponseObject, error) {
	var treatment api.Treatment
	err := s.store.InReadTx(ctx, func(q db.Querier) error {
		var err error
		treatment, err = loadTreatment(ctx, q, request.TenantId.String(), request.TreatmentId.String())
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.GetTreatment200JSONResponse{Body: treatment, Headers: api.GetTreatment200ResponseHeaders{ETag: etag(treatment.Version)}}, nil
}

func (s *Server) CreateTreatment(ctx context.Context, request api.CreateTreatmentRequestObject) (api.CreateTreatmentResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	treatment, exists, err := createRecord(ctx, s, tenantID, api.RecordTypeTreatment, b.Id, func(q db.Querier, id string) error {
		content, err := checkTreatment(ctx, q, tenantID, id, api.TreatmentInput{
			HiveId: b.HiveId, ProductId: b.ProductId, Type: b.Type, Method: b.Method, Applications: b.Applications,
			RemovedAt: b.RemovedAt, EffectDays: b.EffectDays, WithdrawalDays: b.WithdrawalDays,
			Veterinarian: b.Veterinarian, Notes: b.Notes,
		})
		if err != nil {
			return err
		}
		return saveTreatment(ctx, q, content)
	}, loadTreatment)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateTreatment200JSONResponse{Body: treatment, Headers: api.CreateTreatment200ResponseHeaders{ETag: etag(treatment.Version)}}, nil
	}
	return api.CreateTreatment201JSONResponse{Body: treatment, Headers: api.CreateTreatment201ResponseHeaders{ETag: etag(treatment.Version)}}, nil
}

func (s *Server) UpdateTreatment(ctx context.Context, request api.UpdateTreatmentRequestObject) (api.UpdateTreatmentResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.TreatmentId.String()
	treatment, err := changeRecord(ctx, s, tenantID, api.RecordTypeTreatment, request.TreatmentId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		content, err := checkTreatment(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetTreatment(ctx, db.GetTreatmentParams{TenantID: tenantID, ID: id})
		if err != nil {
			return false, nil, err
		}
		applications, err := q.ListApplications(ctx, []string{id})
		return !reflect.DeepEqual(content, treatmentContent{current.Treatment, applications}), func() error { return saveTreatment(ctx, q, content) }, err
	}, loadTreatment)
	if err != nil {
		return nil, err
	}
	return api.UpdateTreatment200JSONResponse{Body: treatment, Headers: api.UpdateTreatment200ResponseHeaders{ETag: etag(treatment.Version)}}, nil
}

func (s *Server) DeleteTreatment(ctx context.Context, request api.DeleteTreatmentRequestObject) (api.DeleteTreatmentResponseObject, error) {
	id := request.TreatmentId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeTreatment, request.TreatmentId, request.Params.IfMatch, func(q db.Querier) error {
		return q.DeleteTreatment(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteTreatment204Response{}, nil
}

func loadTreatment(ctx context.Context, q db.Querier, tenantID, id string) (api.Treatment, error) {
	row, err := q.GetTreatment(ctx, db.GetTreatmentParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Treatment{}, notFoundIfNoRows(err)
	}
	treatments, err := toTreatments(ctx, q, []db.GetTreatmentRow{row})
	if err != nil {
		return api.Treatment{}, err
	}
	return treatments[0], nil
}

func saveTreatment(ctx context.Context, q db.Querier, content treatmentContent) error {
	if err := q.SaveTreatment(ctx, db.SaveTreatmentParams(content.row)); err != nil {
		return err
	}
	if err := q.DeleteApplications(ctx, content.row.ID); err != nil {
		return err
	}
	for _, a := range content.applications {
		if err := q.CreateApplication(ctx, db.CreateApplicationParams(a)); err != nil {
			return err
		}
	}
	return nil
}

// checkTreatment checks the input, including references to other records, and
// returns the content to store.
func checkTreatment(ctx context.Context, q db.Querier, tenantID, id string, in api.TreatmentInput) (treatmentContent, error) {
	var none treatmentContent
	if err := checkHiveExists(ctx, q, tenantID, in.HiveId); err != nil {
		return none, err
	}
	if _, err := q.GetTreatmentProduct(ctx, db.GetTreatmentProductParams{TenantID: tenantID, ID: in.ProductId.String()}); isNoRows(err) {
		return none, invalidField("/productId", "not_found", "There is no such product.")
	} else if err != nil {
		return none, err
	}
	if in.Type != api.Repeated && len(in.Applications) > 1 {
		return none, invalidField("/applications", "maxItems", fmt.Sprintf("A %s treatment has exactly one application.", in.Type))
	}

	applications := make([]db.TreatmentApplication, len(in.Applications))
	for i, a := range in.Applications {
		applications[i] = db.TreatmentApplication{
			TreatmentID: id, AppliedAt: store.Millis(a.AppliedAt), Amount: a.Amount, Unit: string(a.Unit),
			BatchNumber: optionalText(a.BatchNumber), SupplierName: optionalText(a.SupplierName), SupplierAddress: optionalText(a.SupplierAddress),
			ReceiptNumber: optionalText(a.ReceiptNumber), DurationDays: toInt64(a.DurationDays), TreatedBy: optionalText(a.TreatedBy), Notes: optionalText(a.Notes),
		}
	}
	slices.SortStableFunc(applications, func(a, b db.TreatmentApplication) int { return cmp.Compare(a.AppliedAt, b.AppliedAt) })
	for i := range applications {
		applications[i].Position = int64(i)
	}

	row := db.Treatment{
		ID: id, TenantID: tenantID, HiveID: in.HiveId.String(), ProductID: in.ProductId.String(), Type: string(in.Type), Method: string(in.Method),
		StartedAt: applications[0].AppliedAt, RemovedAt: store.OptionalMillis(in.RemovedAt), // the spec requires an application
		EffectDays: int64(in.EffectDays), WithdrawalDays: int64(in.WithdrawalDays), Veterinarian: optionalText(in.Veterinarian), Notes: optionalText(in.Notes),
	}
	if row.RemovedAt != nil {
		if in.Type != api.Continuous {
			return none, invalidField("/removedAt", "not_allowed", "Only allowed for a continuous treatment.")
		}
		if *row.RemovedAt <= row.StartedAt {
			return none, invalidField("/removedAt", "not_after_start", "Must be after the application.")
		}
	}
	if end := endOf(row, applications); end != nil {
		row.EffectUntil = new(*end + row.EffectDays*(24*time.Hour).Milliseconds())
	}
	return treatmentContent{row, applications}, nil
}

// endOf returns the end of a treatment, or nil if the product is still in the hive.
func endOf(t db.Treatment, applications []db.TreatmentApplication) *int64 {
	if api.TreatmentType(t.Type) == api.Continuous {
		return t.RemovedAt
	}
	return &applications[len(applications)-1].AppliedAt
}

// toTreatments loads the applications of all treatments in one go and converts them.
func toTreatments(ctx context.Context, q db.Querier, rows []db.GetTreatmentRow) ([]api.Treatment, error) {
	treatments := make([]api.Treatment, 0, len(rows))
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.Treatment.ID
	}
	all, err := q.ListApplications(ctx, ids)
	if err != nil {
		return nil, err
	}
	applications := map[string][]db.TreatmentApplication{}
	for _, a := range all {
		applications[a.TreatmentID] = append(applications[a.TreatmentID], a)
	}
	for _, row := range rows {
		r, t := row.Record, row.Treatment
		treatment := api.Treatment{
			Id: uuid.MustParse(r.ID), Version: r.Version,
			CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
			UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
			HiveId: uuid.MustParse(t.HiveID), ProductId: uuid.MustParse(t.ProductID), Type: api.TreatmentType(t.Type), Method: api.TreatmentMethod(t.Method),
			RemovedAt: store.OptionalTime(t.RemovedAt), EffectDays: int(t.EffectDays), WithdrawalDays: int(t.WithdrawalDays),
			Veterinarian: t.Veterinarian, Notes: t.Notes,
			StartedAt: new(store.Time(t.StartedAt)), EndedAt: store.OptionalTime(endOf(t, applications[t.ID])), EffectUntil: store.OptionalTime(t.EffectUntil),
		}
		for _, a := range applications[t.ID] {
			treatment.Applications = append(treatment.Applications, api.Application{
				AppliedAt: store.Time(a.AppliedAt), Amount: a.Amount, Unit: api.ApplicationUnit(a.Unit), BatchNumber: a.BatchNumber,
				SupplierName: a.SupplierName, SupplierAddress: a.SupplierAddress, ReceiptNumber: a.ReceiptNumber,
				DurationDays: toInt(a.DurationDays), TreatedBy: a.TreatedBy, Notes: a.Notes,
			})
		}
		treatments = append(treatments, treatment)
	}
	return treatments, nil
}
