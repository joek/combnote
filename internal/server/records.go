package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"beekeeper/internal/api"
	"beekeeper/internal/store"
	"beekeeper/internal/store/db"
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
// marks the record as deleted. Deleting a deleted record succeeds.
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

func (p position) cursor() *string {
	data, _ := json.Marshal(p) // strings always marshal
	cursor := base64.RawURLEncoding.EncodeToString(data)
	return &cursor
}

func pageAfter(cursor *string, limit *int) (after position, rows int, err error) {
	rows = defaultLimit
	if limit != nil {
		rows = *limit
	}
	if cursor != nil {
		data, err := base64.RawURLEncoding.DecodeString(*cursor)
		if err != nil || json.Unmarshal(data, &after) != nil {
			return after, 0, errBadCursor
		}
	}
	return after, rows, nil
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
