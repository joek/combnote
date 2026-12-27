package server

import (
	"context"
	"reflect"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

// noDueDate is stored for tasks without a due date. It sorts after all dates.
const noDueDate = "none"

func (s *Server) ListTasks(ctx context.Context, request api.ListTasksRequestObject) (api.ListTasksResponseObject, error) {
	after, limit, err := pageAfter(request.Params.Cursor, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListTasks(ctx, db.ListTasksParams{
		TenantID: request.TenantId.String(), HiveID: optionalID(request.Params.HiveId), Open: request.Params.Open,
		AfterDue: after.Name, AfterID: after.ID, MaxRows: int64(limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListTasks200JSONResponse{Items: []api.Task{}}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1].Task
		page.NextCursor = encodeCursor(position{last.DueOn, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toTask(row.Record, row.Task))
	}
	return page, nil
}

func (s *Server) GetTask(ctx context.Context, request api.GetTaskRequestObject) (api.GetTaskResponseObject, error) {
	task, err := loadTask(ctx, s.store, request.TenantId.String(), request.TaskId.String())
	if err != nil {
		return nil, err
	}
	return api.GetTask200JSONResponse{Body: task, Headers: api.GetTask200ResponseHeaders{ETag: etag(task.Version)}}, nil
}

func (s *Server) CreateTask(ctx context.Context, request api.CreateTaskRequestObject) (api.CreateTaskResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	task, exists, err := createRecord(ctx, s, tenantID, api.RecordTypeTask, b.Id, func(q db.Querier, id string) error {
		row, err := checkTask(ctx, q, tenantID, id, api.TaskInput{
			Title: b.Title, HiveId: b.HiveId, ApiaryId: b.ApiaryId, DueOn: b.DueOn, CompletedAt: b.CompletedAt, Notes: b.Notes,
		})
		if err != nil {
			return err
		}
		return q.SaveTask(ctx, db.SaveTaskParams(row))
	}, loadTask)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateTask200JSONResponse{Body: task, Headers: api.CreateTask200ResponseHeaders{ETag: etag(task.Version)}}, nil
	}
	return api.CreateTask201JSONResponse{Body: task, Headers: api.CreateTask201ResponseHeaders{ETag: etag(task.Version)}}, nil
}

func (s *Server) UpdateTask(ctx context.Context, request api.UpdateTaskRequestObject) (api.UpdateTaskResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.TaskId.String()
	task, err := changeRecord(ctx, s, tenantID, api.RecordTypeTask, request.TaskId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		row, err := checkTask(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetTask(ctx, db.GetTaskParams{TenantID: tenantID, ID: id})
		return !reflect.DeepEqual(row, current.Task), func() error { return q.SaveTask(ctx, db.SaveTaskParams(row)) }, err
	}, loadTask)
	if err != nil {
		return nil, err
	}
	return api.UpdateTask200JSONResponse{Body: task, Headers: api.UpdateTask200ResponseHeaders{ETag: etag(task.Version)}}, nil
}

func (s *Server) DeleteTask(ctx context.Context, request api.DeleteTaskRequestObject) (api.DeleteTaskResponseObject, error) {
	id := request.TaskId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeTask, request.TaskId, request.Params.IfMatch, func(q db.Querier) error {
		return q.DeleteTask(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteTask204Response{}, nil
}

func loadTask(ctx context.Context, q db.Querier, tenantID, id string) (api.Task, error) {
	row, err := q.GetTask(ctx, db.GetTaskParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Task{}, notFoundIfNoRows(err)
	}
	return toTask(row.Record, row.Task), nil
}

// checkTask checks the input and returns the content to store.
func checkTask(ctx context.Context, q db.Querier, tenantID, id string, in api.TaskInput) (db.Task, error) {
	var none db.Task
	title, err := requiredText("/title", in.Title)
	if err != nil {
		return none, err
	}
	if in.HiveId != nil && in.ApiaryId != nil {
		return none, invalidField("/apiaryId", "not_allowed", "Not allowed together with hiveId.")
	}
	if in.HiveId != nil {
		if err := checkHiveExists(ctx, q, tenantID, *in.HiveId); err != nil {
			return none, err
		}
	}
	if in.ApiaryId != nil {
		if _, err := q.GetApiary(ctx, db.GetApiaryParams{TenantID: tenantID, ID: in.ApiaryId.String()}); isNoRows(err) {
			return none, invalidField("/apiaryId", "not_found", "There is no such apiary.")
		} else if err != nil {
			return none, err
		}
	}
	due := noDueDate
	if in.DueOn != nil {
		due = in.DueOn.Format(time.DateOnly)
	}
	return db.Task{
		ID: id, TenantID: tenantID, Title: title, HiveID: optionalID(in.HiveId), ApiaryID: optionalID(in.ApiaryId),
		DueOn: due, CompletedAt: store.OptionalMillis(in.CompletedAt), Notes: optionalText(in.Notes),
	}, nil
}

func toTask(r db.Record, t db.Task) api.Task {
	return api.Task{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		Title: t.Title, HiveId: toOptionalID(t.HiveID), ApiaryId: toOptionalID(t.ApiaryID),
		DueOn: toDate(t.DueOn), CompletedAt: store.OptionalTime(t.CompletedAt), Notes: t.Notes,
	}
}

func toDate(due string) *openapi_types.Date {
	day, err := time.Parse(time.DateOnly, due)
	if err != nil { // noDueDate
		return nil
	}
	return &openapi_types.Date{Time: day}
}
