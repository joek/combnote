package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"time"

	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/photo"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

// photoGracePeriod is how long the files of deleted photos are kept, so that they are
// still there for a backup of the database made before the deletion.
const photoGracePeriod = 7 * 24 * time.Hour

var (
	errImageExists      = newProblem(http.StatusConflict, "image_exists", "Another image has already been uploaded for this photo.")
	errImageUnsupported = newProblem(http.StatusUnsupportedMediaType, "unsupported_image", "Only JPEG, PNG and WebP images are supported.")
	errImageInvalid     = newProblem(http.StatusUnprocessableEntity, "invalid_image", "The image is damaged or incomplete.")
	errTooLarge         = newProblem(http.StatusRequestEntityTooLarge, "too_large", "The request is too large.")
	errTooManyPixels    = newProblem(http.StatusRequestEntityTooLarge, "too_large", "The image has too many pixels.")
)

func photoKey(tenantID, id string) string     { return tenantID + "/" + id }
func thumbnailKey(tenantID, id string) string { return photoKey(tenantID, id) + ".thumbnail" }

func (s *Server) ListPhotos(ctx context.Context, request api.ListPhotosRequestObject) (api.ListPhotosResponseObject, error) {
	p := request.Params
	w, err := eventsBefore(p.Cursor, p.Limit, nil, nil)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListPhotos(ctx, db.ListPhotosParams{
		TenantID: request.TenantId.String(), OwnerType: (*string)(p.OwnerType), OwnerID: optionalID(p.OwnerId),
		BeforeTime: w.before.Time, BeforeID: w.before.ID, MaxRows: int64(w.limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	page := api.ListPhotos200JSONResponse{Items: []api.Photo{}}
	if len(rows) > w.limit {
		rows = rows[:w.limit]
		last := rows[w.limit-1].Record
		page.NextCursor = encodeCursor(moment{last.CreatedAt, last.ID})
	}
	for _, row := range rows {
		page.Items = append(page.Items, toPhoto(row.Record, row.Photo))
	}
	return page, nil
}

func (s *Server) GetPhoto(ctx context.Context, request api.GetPhotoRequestObject) (api.GetPhotoResponseObject, error) {
	p, err := loadPhoto(ctx, s.store, request.TenantId.String(), request.PhotoId.String())
	if err != nil {
		return nil, err
	}
	return api.GetPhoto200JSONResponse{Body: p, Headers: api.GetPhoto200ResponseHeaders{ETag: etag(p.Version)}}, nil
}

func (s *Server) CreatePhoto(ctx context.Context, request api.CreatePhotoRequestObject) (api.CreatePhotoResponseObject, error) {
	tenantID, b := request.TenantId.String(), request.Body
	p, exists, err := createRecord(ctx, s, tenantID, api.RecordTypePhoto, b.Id, func(q db.Querier, id string) error {
		row, err := checkPhoto(ctx, q, tenantID, id, api.PhotoInput{
			OwnerType: b.OwnerType, OwnerId: b.OwnerId, TakenAt: b.TakenAt, Caption: b.Caption,
		})
		if err != nil {
			return err
		}
		return q.SavePhoto(ctx, row)
	}, loadPhoto)
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreatePhoto200JSONResponse{Body: p, Headers: api.CreatePhoto200ResponseHeaders{ETag: etag(p.Version)}}, nil
	}
	return api.CreatePhoto201JSONResponse{Body: p, Headers: api.CreatePhoto201ResponseHeaders{ETag: etag(p.Version)}}, nil
}

func (s *Server) UpdatePhoto(ctx context.Context, request api.UpdatePhotoRequestObject) (api.UpdatePhotoResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.PhotoId.String()
	p, err := changeRecord(ctx, s, tenantID, api.RecordTypePhoto, request.PhotoId, request.Params.IfMatch, func(q db.Querier) (bool, func() error, error) {
		row, err := checkPhoto(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return false, nil, err
		}
		current, err := q.GetPhoto(ctx, db.GetPhotoParams{TenantID: tenantID, ID: id})
		c := current.Photo
		stored := db.SavePhotoParams{ID: c.ID, TenantID: c.TenantID, OwnerType: c.OwnerType, OwnerID: c.OwnerID, TakenAt: c.TakenAt, Caption: c.Caption}
		return !reflect.DeepEqual(row, stored), func() error { return q.SavePhoto(ctx, row) }, err
	}, loadPhoto)
	if err != nil {
		return nil, err
	}
	return api.UpdatePhoto200JSONResponse{Body: p, Headers: api.UpdatePhoto200ResponseHeaders{ETag: etag(p.Version)}}, nil
}

func (s *Server) DeletePhoto(ctx context.Context, request api.DeletePhotoRequestObject) (api.DeletePhotoResponseObject, error) {
	id := request.PhotoId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypePhoto, request.PhotoId, request.Params.IfMatch, func(q db.Querier) error {
		return s.removePhoto(ctx, q, request.TenantId.String(), id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeletePhoto204Response{}, nil
}

func loadPhoto(ctx context.Context, q db.Querier, tenantID, id string) (api.Photo, error) {
	row, err := q.GetPhoto(ctx, db.GetPhotoParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Photo{}, notFoundIfNoRows(err)
	}
	return toPhoto(row.Record, row.Photo), nil
}

// checkPhoto checks the input and returns the content to store.
func checkPhoto(ctx context.Context, q db.Querier, tenantID, id string, in api.PhotoInput) (db.SavePhotoParams, error) {
	owner, err := q.GetRecord(ctx, in.OwnerId.String())
	if err != nil && !isNoRows(err) {
		return db.SavePhotoParams{}, err
	}
	if err != nil || owner.TenantID != tenantID || owner.Type != string(in.OwnerType) || owner.Deleted {
		return db.SavePhotoParams{}, invalidField("/ownerId", "not_found", "There is no such record of this type.")
	}
	return db.SavePhotoParams{
		ID: id, TenantID: tenantID, OwnerType: string(in.OwnerType), OwnerID: in.OwnerId.String(),
		TakenAt: store.OptionalMillis(in.TakenAt), Caption: optionalText(in.Caption),
	}, nil
}

func readImage(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(body)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, errTooLarge
	}
	if err != nil {
		return nil, newProblem(http.StatusBadRequest, "bad_request", "The image could not be read.")
	}
	return data, nil
}

// reserveUpload lets one upload through at a time: decoding takes much memory, and
// uploads of the same image must not get in each other's way.
func (s *Server) reserveUpload(ctx context.Context) (release func(), err error) {
	select {
	case s.uploads <- struct{}{}:
		return func() { <-s.uploads }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func processImage(data []byte) (photo.Photo, error) {
	image, err := photo.Process(data)
	switch {
	case errors.Is(err, photo.ErrUnsupported):
		return image, errImageUnsupported
	case errors.Is(err, photo.ErrInvalid):
		return image, errImageInvalid
	case errors.Is(err, photo.ErrTooLarge):
		return image, errTooManyPixels
	}
	return image, err
}

// UploadPhotoContent stores the image of a photo. The version of the photo stays the
// same, because nobody edited it, but offline clients are told about the new state.
func (s *Server) UploadPhotoContent(ctx context.Context, request api.UploadPhotoContentRequestObject) (api.UploadPhotoContentResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.PhotoId.String()
	if _, err := loadPhoto(ctx, s.store, tenantID, id); err != nil {
		return nil, err // before receiving the image
	}
	data, err := readImage(request.Body)
	if err != nil {
		return nil, err
	}
	release, err := s.reserveUpload(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	image, err := processImage(data)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(image.Data)
	hash := hex.EncodeToString(sum[:])

	result, err := loadPhoto(ctx, s.store, tenantID, id)
	if err != nil {
		return nil, err
	}
	if *result.State == api.Uploaded && *result.Sha256 != hash {
		return nil, errImageExists
	}
	if *result.State == api.Pending {
		// First the files, then the database: a photo marked as uploaded always has its files.
		if err := errors.Join(s.blobs.Put(ctx, photoKey(tenantID, id), image.Data), s.blobs.Put(ctx, thumbnailKey(tenantID, id), image.Thumbnail)); err != nil {
			return nil, fmt.Errorf("store photo: %w", err)
		}
		err := s.store.InTx(ctx, func(q db.Querier) error {
			if _, err := loadPhoto(ctx, q, tenantID, id); err != nil {
				return err // deleted in the meantime; CleanUp deletes the files
			}
			size := int64(len(image.Data))
			if err := q.SetPhotoContent(ctx, db.SetPhotoContentParams{ID: id, ContentType: &image.ContentType, Size: &size, Sha256: &hash}); err != nil {
				return err
			}
			seq, err := q.NextChange(ctx, tenantID)
			if err != nil {
				return err
			}
			if err := q.RenumberRecord(ctx, db.RenumberRecordParams{ChangeSeq: seq, ID: id}); err != nil {
				return err
			}
			result, err = loadPhoto(ctx, q, tenantID, id)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return api.UploadPhotoContent200JSONResponse{Body: result, Headers: api.UploadPhotoContent200ResponseHeaders{ETag: etag(result.Version)}}, nil
}

func (s *Server) GetPhotoContent(ctx context.Context, request api.GetPhotoContentRequestObject) (api.GetPhotoContentResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.PhotoId.String()
	p, err := loadPhoto(ctx, s.store, tenantID, id)
	if err != nil {
		return nil, err
	}
	if *p.State != api.Uploaded {
		return nil, errNotFound
	}
	image := imageResponse{request: ctx.Value(requestKey).(*http.Request), contentType: *p.ContentType, tag: *p.Sha256}
	key := photoKey(tenantID, id)
	if request.Params.Variant != nil && *request.Params.Variant == api.Thumbnail {
		image.contentType, image.tag, key = photo.ThumbnailType, image.tag+"-thumbnail", thumbnailKey(tenantID, id)
	}
	if image.file, err = s.blobs.Open(ctx, key); err != nil {
		return nil, fmt.Errorf("open photo: %w", err)
	}
	return image, nil
}

// imageResponse sends an image, or 304 if the client already has it.
type imageResponse struct {
	request     *http.Request
	file        io.ReadSeekCloser
	contentType string
	tag         string
}

func (i imageResponse) VisitGetPhotoContentResponse(w http.ResponseWriter) error { return i.visit(w) }
func (i imageResponse) VisitGetMyAvatarResponse(w http.ResponseWriter) error     { return i.visit(w) }

func (i imageResponse) visit(w http.ResponseWriter) error {
	defer i.file.Close()
	h := w.Header()
	h.Set("Content-Type", i.contentType)
	h.Set("ETag", `"`+i.tag+`"`)
	h.Set("Cache-Control", "private, no-cache") // may be kept, but access is checked each time
	http.ServeContent(w, i.request, "", time.Time{}, i.file)
	return nil
}

// removePhoto deletes the content of a photo and schedules its files for deletion,
// also for pending photos, whose upload may have been interrupted.
func (s *Server) removePhoto(ctx context.Context, q db.Querier, tenantID, id string) error {
	if err := q.DeletePhoto(ctx, id); err != nil {
		return err
	}
	return q.CreateDeletedPhoto(ctx, db.CreateDeletedPhotoParams{ID: id, TenantID: tenantID, DeletedAt: store.Millis(s.now())})
}

// removePhotosOf deletes the photos of a record that is being deleted.
func (s *Server) removePhotosOf(ctx context.Context, q db.Querier, owner db.Record) error {
	photos, err := q.ListPhotoRecordsOf(ctx, owner.ID)
	if err != nil {
		return err
	}
	for _, p := range photos {
		if err := s.removePhoto(ctx, q, p.TenantID, p.ID); err != nil {
			return err
		}
		if err := s.touch(ctx, q, p, true); err != nil {
			return err
		}
	}
	return nil
}

// deletePhotoFiles deletes the files of photos whose grace period is over.
func (s *Server) deletePhotoFiles(ctx context.Context) error {
	photos, err := s.store.ListDeletedPhotos(ctx, store.Millis(s.now().Add(-photoGracePeriod)))
	if err != nil {
		return err
	}
	for _, p := range photos {
		if err := errors.Join(s.blobs.Delete(ctx, photoKey(p.TenantID, p.ID)), s.blobs.Delete(ctx, thumbnailKey(p.TenantID, p.ID))); err != nil {
			slog.ErrorContext(ctx, "could not delete the files of a photo", "photo", p.ID, "error", err)
			continue // tried again next time
		}
		if err := s.store.DropDeletedPhoto(ctx, p.ID); err != nil {
			return err
		}
	}
	return nil
}

func toPhoto(r db.Record, p db.Photo) api.Photo {
	state := api.Pending
	if p.Sha256 != nil {
		state = api.Uploaded
	}
	return api.Photo{
		Id: uuid.MustParse(r.ID), Version: r.Version,
		CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
		UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
		OwnerType: api.PhotoOwnerType(p.OwnerType), OwnerId: uuid.MustParse(p.OwnerID), TakenAt: store.OptionalTime(p.TakenAt), Caption: p.Caption,
		State: &state, ContentType: p.ContentType, Size: p.Size, Sha256: p.Sha256,
	}
}
