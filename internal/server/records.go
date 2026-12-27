package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

// This file holds what all types of beekeeping records have in common: IDs chosen
// by clients, versions, and the numbering of changes for offline clients. All
// functions that change records must run in a transaction.

var (
	errIDInUse         = newProblem(http.StatusConflict, "id_in_use", "The ID belongs to another record.")
	errIDDeleted       = newProblem(http.StatusConflict, "id_deleted", "The record with this ID has been deleted.")
	errVersionRequired = newProblem(http.StatusPreconditionRequired, "version_required", "Send the ETag of the record in the If-Match header.")
	errVersionMismatch = newProblem(http.StatusPreconditionFailed, "version_mismatch", "The record has been changed in the meantime.")
)

// addRecord registers a new record. If a record with this ID already exists in the
// tenant, exists is true and the caller must return it unchanged, so that clients
// can safely repeat a request.
func (s *Server) addRecord(ctx context.Context, q db.Querier, tenantID string, kind api.RecordType, wanted *openapi_types.UUID) (id string, exists bool, err error) {
	id = newID()
	if wanted != nil {
		id = wanted.String()
		record, err := q.GetRecord(ctx, id)
		switch {
		case isNoRows(err):
		case err != nil:
			return "", false, err
		case record.TenantID != tenantID || record.Type != string(kind):
			return "", false, errIDInUse
		case record.Deleted:
			return "", false, errIDDeleted
		default:
			return id, true, nil
		}
	}
	seq, err := q.NextChange(ctx, tenantID)
	if err != nil {
		return "", false, err
	}
	return id, false, q.CreateRecord(ctx, db.CreateRecordParams{
		ID: id, TenantID: tenantID, Type: string(kind), ChangeSeq: seq, Now: store.Millis(s.now()), UserID: caller(ctx).user.ID,
	})
}

// loader reads a record in the form in which it is sent to clients. It returns
// errNotFound if the tenant has no such record.
type loader[T any] func(ctx context.Context, q db.Querier, tenantID, id string) (T, error)

// createRecord adds a record unless it exists already, and returns it. The function
// save checks and stores the content.
func createRecord[T any](ctx context.Context, s *Server, tenantID string, kind api.RecordType, wanted *openapi_types.UUID, save func(q db.Querier, id string) error, load loader[T]) (result T, exists bool, err error) {
	err = s.store.InTx(ctx, func(q db.Querier) error {
		var id string
		var err error
		if id, exists, err = s.addRecord(ctx, q, tenantID, kind, wanted); err != nil {
			return err
		}
		if !exists {
			if err := save(q, id); err != nil {
				return err
			}
		}
		result, err = load(ctx, q, tenantID, id)
		return err
	})
	return result, exists, err
}

// changeRecord updates a record and returns it. The function compare checks the new
// content and reports whether it differs from the stored one; if so, it also returns
// a function that stores it, which runs after the version has been checked.
func changeRecord[T any](ctx context.Context, s *Server, tenantID string, kind api.RecordType, id openapi_types.UUID, ifMatch *string, compare func(q db.Querier) (changed bool, save func() error, err error), load loader[T]) (result T, err error) {
	err = s.store.InTx(ctx, func(q db.Querier) error {
		record, err := q.GetRecord(ctx, id.String())
		if err != nil {
			return notFoundIfNoRows(err)
		}
		if record.TenantID != tenantID || record.Type != string(kind) || record.Deleted {
			return errNotFound
		}
		changed, save, err := compare(q)
		if err != nil {
			return err
		}
		if err := s.updateRecord(ctx, q, record, ifMatch, changed); err != nil {
			return err
		}
		if changed {
			if err := save(); err != nil {
				return err
			}
		}
		result, err = load(ctx, q, tenantID, id.String())
		return err
	})
	return result, err
}

// deleteAll deletes records that belong to a hive or apiary that is being deleted.
func (s *Server) deleteAll(ctx context.Context, q db.Querier, records []db.Record) error {
	remove := map[api.RecordType]func(context.Context, string) error{
		api.RecordTypeInspection: q.DeleteInspection, api.RecordTypeVarroaCount: q.DeleteVarroaCount, api.RecordTypeQueen: q.DeleteQueen,
		api.RecordTypeFeeding: q.DeleteFeeding, api.RecordTypeHarvest: q.DeleteHarvest, api.RecordTypeTask: q.DeleteTask,
	}
	for _, record := range records {
		if err := remove[api.RecordType(record.Type)](ctx, record.ID); err != nil {
			return err
		}
		if err := s.removePhotosOf(ctx, q, record); err != nil {
			return err
		}
		if err := s.touch(ctx, q, record, true); err != nil {
			return err
		}
	}
	return nil
}

// updateRecord checks the version and counts the change. If changed is false, the
// content is already as requested; that succeeds with any version, so that clients
// can safely repeat a request.
func (s *Server) updateRecord(ctx context.Context, q db.Querier, record db.Record, ifMatch *string, changed bool) error {
	if ifMatch == nil {
		return errVersionRequired
	}
	if !changed {
		return nil
	}
	if !matches(*ifMatch, record.Version) {
		return errVersionMismatch
	}
	return s.touch(ctx, q, record, false)
}

// deleteRecord checks the version, runs remove, which must delete the content, and
// marks the record as deleted, together with its photos. Deleting a deleted record succeeds.
func (s *Server) deleteRecord(ctx context.Context, tenantID string, kind api.RecordType, id openapi_types.UUID, ifMatch *string, remove func(db.Querier) error) error {
	return s.store.InTx(ctx, func(q db.Querier) error {
		record, err := q.GetRecord(ctx, id.String())
		if err != nil {
			return notFoundIfNoRows(err)
		}
		switch {
		case record.TenantID != tenantID || record.Type != string(kind):
			return errNotFound
		case record.Deleted:
			return nil
		case ifMatch == nil:
			return errVersionRequired
		case !matches(*ifMatch, record.Version):
			return errVersionMismatch
		}
		if err := remove(q); err != nil {
			return err
		}
		if err := s.removePhotosOf(ctx, q, record); err != nil {
			return err
		}
		return s.touch(ctx, q, record, true)
	})
}

func (s *Server) touch(ctx context.Context, q db.Querier, record db.Record, deleted bool) error {
	seq, err := q.NextChange(ctx, record.TenantID)
	if err != nil {
		return err
	}
	return q.TouchRecord(ctx, db.TouchRecordParams{
		ID: record.ID, ChangeSeq: seq, Deleted: deleted, Now: store.Millis(s.now()), UserID: caller(ctx).user.ID,
	})
}

func etag(version int64) *string {
	tag := `"` + strconv.FormatInt(version, 10) + `"`
	return &tag
}

// matches compares an If-Match header with a version. It accepts weak tags, because
// reverse proxies turn tags into weak ones when they compress a response.
func matches(ifMatch string, version int64) bool {
	return strings.TrimPrefix(strings.TrimSpace(ifMatch), "W/") == *etag(version)
}

// position is the last record of a page in a list sorted by name.
type position struct {
	Name string `json:"n"`
	ID   string `json:"i"`
}

// moment is the last record of a page in a list sorted by time, newest first.
type moment struct {
	Time int64  `json:"t"`
	ID   string `json:"i"`
}

func encodeCursor[T position | moment](last T) *string {
	data, _ := json.Marshal(last) // these types always marshal
	return new(base64.RawURLEncoding.EncodeToString(data))
}

func decodeCursor[T position | moment](cursor string) (last T, err error) {
	data, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || json.Unmarshal(data, &last) != nil {
		return last, errBadCursor
	}
	return last, nil
}

// pageAfter reads the parameters of a list sorted by name.
func pageAfter(cursor *string, limit *int) (after position, rows int, err error) {
	if cursor != nil {
		after, err = decodeCursor[position](*cursor)
	}
	return after, limitOrDefault(limit), err
}

// window selects a page of a list sorted by time, newest first.
type window struct {
	from, to int64
	before   moment
	limit    int
}

// eventsBefore reads the parameters of a list sorted by time.
func eventsBefore(cursor *string, limit *int, from, to *time.Time) (window, error) {
	w := window{from: math.MinInt64, to: math.MaxInt64, before: moment{Time: math.MaxInt64}, limit: limitOrDefault(limit)}
	if from != nil {
		w.from = store.Millis(*from)
	}
	if to != nil {
		w.to = store.Millis(*to)
	}
	var err error
	if cursor != nil {
		w.before, err = decodeCursor[moment](*cursor)
	}
	return w, err
}

func limitOrDefault(limit *int) int {
	if limit == nil {
		return defaultLimit
	}
	return *limit
}

// optionalText trims a text and treats a blank one as missing.
func optionalText(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func optionalID(id *openapi_types.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

func toOptionalID(id *string) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	u := uuid.MustParse(*id)
	return &u
}
