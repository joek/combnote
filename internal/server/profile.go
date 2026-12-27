package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/auth"
	"github.com/joek/combnote/internal/photo"
	"github.com/joek/combnote/internal/store/db"
)

func avatarKey(userID string) string { return "avatars/" + userID }

func (s *Server) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	me, err := s.loadMe(ctx, caller(ctx).user)
	if err != nil {
		return nil, err
	}
	return api.GetMe200JSONResponse(me), nil
}

func (s *Server) loadMe(ctx context.Context, user db.User) (api.Me, error) {
	p := caller(ctx)
	rows, err := s.store.ListUserMemberships(ctx, user.ID)
	if err != nil {
		return api.Me{}, err
	}
	me := api.Me{
		User: toUser(user), LoginName: user.Name, DisplayName: user.DisplayName, Avatar: user.Avatar,
		SuperAdmin: p.superAdmin, Memberships: []api.Membership{},
	}
	for _, row := range rows {
		role := api.Role(row.Role)
		if p.token != nil {
			if p.token.TenantID != row.Tenant.ID {
				continue
			}
			role = auth.Lower(role, api.Role(p.token.Role))
		}
		me.Memberships = append(me.Memberships, api.Membership{Tenant: toTenant(row.Tenant), Role: role})
	}
	return me, nil
}

func (s *Server) UpdateMe(ctx context.Context, request api.UpdateMeRequestObject) (api.UpdateMeResponseObject, error) {
	name := request.Body.DisplayName
	if name != nil {
		trimmed, err := requiredText("/displayName", *name)
		if err != nil {
			return nil, err
		}
		name = &trimmed
	}
	user, err := s.store.SetDisplayName(ctx, db.SetDisplayNameParams{ID: caller(ctx).user.ID, DisplayName: name})
	if err != nil {
		return nil, err
	}
	me, err := s.loadMe(ctx, user)
	if err != nil {
		return nil, err
	}
	return api.UpdateMe200JSONResponse(me), nil
}

// UploadMyAvatar stores a small version of the image under a fixed name, which
// replaces the previous one.
func (s *Server) UploadMyAvatar(ctx context.Context, request api.UploadMyAvatarRequestObject) (api.UploadMyAvatarResponseObject, error) {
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
	id := caller(ctx).user.ID
	if err := s.blobs.Put(ctx, avatarKey(id), image.Thumbnail); err != nil {
		return nil, fmt.Errorf("store profile image: %w", err)
	}
	sum := sha256.Sum256(image.Thumbnail)
	user, err := s.store.SetAvatar(ctx, db.SetAvatarParams{ID: id, Avatar: new(hex.EncodeToString(sum[:]))})
	if err != nil {
		return nil, err
	}
	me, err := s.loadMe(ctx, user)
	if err != nil {
		return nil, err
	}
	return api.UploadMyAvatar200JSONResponse(me), nil
}

func (s *Server) GetMyAvatar(ctx context.Context, _ api.GetMyAvatarRequestObject) (api.GetMyAvatarResponseObject, error) {
	user := caller(ctx).user
	if user.Avatar == nil {
		return nil, errNotFound
	}
	file, err := s.blobs.Open(ctx, avatarKey(user.ID))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errNotFound // removed at this moment, or missing in a backup
	}
	if err != nil {
		return nil, fmt.Errorf("open profile image: %w", err)
	}
	return imageResponse{request: ctx.Value(requestKey).(*http.Request), file: file, contentType: photo.ThumbnailType, tag: *user.Avatar}, nil
}

func (s *Server) DeleteMyAvatar(ctx context.Context, _ api.DeleteMyAvatarRequestObject) (api.DeleteMyAvatarResponseObject, error) {
	release, err := s.reserveUpload(ctx) // not at the same time as an upload
	if err != nil {
		return nil, err
	}
	defer release()
	id := caller(ctx).user.ID
	if _, err := s.store.SetAvatar(ctx, db.SetAvatarParams{ID: id}); err != nil {
		return nil, err
	}
	if err := s.blobs.Delete(ctx, avatarKey(id)); err != nil {
		return nil, fmt.Errorf("delete profile image: %w", err)
	}
	return api.DeleteMyAvatar204Response{}, nil
}
