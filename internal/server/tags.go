package server

import (
	"context"
	"net/http"
	"reflect"
	"regexp"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

var errTagInUse = newProblem(http.StatusConflict, "tag_in_use", "Another record has this tag.")

// hexadecimal is the form of NFC and RFID identifiers. Other forms are rejected, not
// converted, so that a client finds its tags under the value it sent.
var hexadecimal = regexp.MustCompile("^[0-9A-F]+$")

func (s *Server) ListTags(ctx context.Context, request api.ListTagsRequestObject) (api.ListTagsResponseObject, error) {
	p := request.Params
	w, err := eventsBefore(p.Cursor, p.Limit, nil, nil)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListTags(ctx, db.ListTagsParams{
		TenantID: request.TenantId.String(), HiveID: optionalID(p.HiveId), Type: (*string)(p.Type), Value: p.Value,
		BeforeTime: w.before.Time, BeforeID: w.before.ID, MaxRows: int64(w.limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListTags200JSONResponse{Items: []api.Tag{}}
	if len(rows) > w.limit {
		rows = rows[:w.limit]
		last := rows[w.limit-1].Record
		page.NextCursor = encodeCursor(moment{last.CreatedAt, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toTag(row.Record, row.Tag))
	}
	return page, nil
}

func (s *Server) GetTag(ctx context.Context, request api.GetTagRequestObject) (api.GetTagResponseObject, error) {
	tag, err := loadTag(ctx, s.store, request.TenantId.String(), request.TagId.String())
	if err != nil {
		return nil, err
	}
	return api.GetTag200JSONResponse{Body: tag, Headers: api.GetTag200ResponseHeaders{ETag: etag(tag.Version)}}, nil
}

func (s *Server) CreateTag(ctx context.Context, request api.CreateTagRequestObject) (api.CreateTagResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	tag, exists, err := createRecord(ctx, s, tenantID, api.RecordTypeTag, b.Id, func(q db.Querier, id string) error {
		row, err := checkTag(ctx, q, tenantID, id, api.TagInput{
			Type: b.Type, Value: b.Value, HiveId: b.HiveId,
		})
		if err != nil {
			return err
		}
		return q.SaveTag(ctx, db.SaveTagParams(row))
	}, loadTag)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateTag200JSONResponse{Body: tag, Headers: api.CreateTag200ResponseHeaders{ETag: etag(tag.Version)}}, nil
	}
	return api.CreateTag201JSONResponse{Body: tag, Headers: api.CreateTag201ResponseHeaders{ETag: etag(tag.Version)}}, nil
}

func (s *Server) UpdateTag(ctx context.Context, request api.UpdateTagRequestObject) (api.UpdateTagResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.TagId.String()
	tag, err := changeRecord(ctx, s, tenantID, api.RecordTypeTag, request.TagId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		row, err := checkTag(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetTag(ctx, db.GetTagParams{TenantID: tenantID, ID: id})
		return !reflect.DeepEqual(row, current.Tag), func() error { return q.SaveTag(ctx, db.SaveTagParams(row)) }, err
	}, loadTag)
	if err != nil {
		return nil, err
	}
	return api.UpdateTag200JSONResponse{Body: tag, Headers: api.UpdateTag200ResponseHeaders{ETag: etag(tag.Version)}}, nil
}

func (s *Server) DeleteTag(ctx context.Context, request api.DeleteTagRequestObject) (api.DeleteTagResponseObject, error) {
	id := request.TagId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeTag, request.TagId, request.Params.IfMatch, func(q db.Querier) error {
		return q.DeleteTag(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteTag204Response{}, nil
}

func loadTag(ctx context.Context, q db.Querier, tenantID, id string) (api.Tag, error) {
	row, err := q.GetTag(ctx, db.GetTagParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Tag{}, notFoundIfNoRows(err)
	}
	return toTag(row.Record, row.Tag), nil
}

// checkTag checks the input and returns the content to store.
func checkTag(ctx context.Context, q db.Querier, tenantID, id string, in api.TagInput) (db.Tag, error) {
	var none db.Tag
	value, err := requiredText("/value", in.Value)
	if err != nil {
		return none, err
	}
	if (in.Type == api.Nfc || in.Type == api.Rfid) && !hexadecimal.MatchString(value) {
		return none, invalidField("/value", "not_hexadecimal", "Must be upper-case hexadecimal without separators.")
	}
	if in.HiveId != nil {
		if err := checkHiveExists(ctx, q, tenantID, *in.HiveId); err != nil {
			return none, err
		}
	}
	other, err := q.FindTag(ctx, db.FindTagParams{TenantID: tenantID, Type: string(in.Type), Value: value})
	if err == nil && other != id {
		return none, errTagInUse
	}
	if err != nil && !isNoRows(err) {
		return none, err
	}
	return db.Tag{ID: id, TenantID: tenantID, Type: string(in.Type), Value: value, HiveID: optionalID(in.HiveId)}, nil
}

func toTag(r db.Record, t db.Tag) api.Tag {
	return api.Tag{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		Type: api.TagType(t.Type), Value: t.Value, HiveId: toOptionalID(t.HiveID),
	}
}
