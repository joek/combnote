package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/auth"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

const defaultLimit = 100

var (
	errLastOwner        = newProblem(http.StatusConflict, "last_owner", "The tenant needs at least one owner.")
	errInvitationExists = newProblem(http.StatusConflict, "invitation_exists", "This email address has already been invited.")
)

func (s *Server) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200Response{}, nil
}

func (s *Server) GetReadiness(ctx context.Context, _ api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	if err := s.store.Ready(ctx); err != nil {
		return nil, newProblem(http.StatusServiceUnavailable, "not_ready", "The database is not available.")
	}
	return api.GetReadiness200Response{}, nil
}

func (s *Server) AdminListTenants(ctx context.Context, request api.AdminListTenantsRequestObject) (api.AdminListTenantsResponseObject, error) {
	limit, after := defaultLimit, ""
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
	}
	if request.Params.Cursor != nil {
		after = *request.Params.Cursor
		if uuid.Validate(after) != nil {
			return nil, errBadCursor
		}
	}
	rows, err := s.store.ListTenants(ctx, db.ListTenantsParams{AfterID: after, MaxRows: int64(limit) + 1})
	if err != nil {
		return nil, err
	}
	page := api.AdminListTenants200JSONResponse{Items: []api.Tenant{}}
	if len(rows) > limit {
		rows = rows[:limit]
		page.NextCursor = &rows[limit-1].ID
	}
	for _, row := range rows {
		page.Items = append(page.Items, toTenant(row))
	}
	return page, nil
}

func (s *Server) AdminCreateTenant(ctx context.Context, request api.AdminCreateTenantRequestObject) (api.AdminCreateTenantResponseObject, error) {
	name, err := requiredText("/name", request.Body.Name)
	if err != nil {
		return nil, err
	}
	var tenant db.Tenant
	err = s.store.InTx(ctx, func(q db.Querier) error {
		var err error
		if tenant, err = q.CreateTenant(ctx, db.CreateTenantParams{ID: newID(), Name: name, CreatedAt: store.Millis(s.now())}); err != nil {
			return err
		}
		_, err = s.invite(ctx, q, tenant.ID, request.Body.OwnerEmail, api.Owner)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.AdminCreateTenant201JSONResponse(toTenant(tenant)), nil
}

func (s *Server) AdminInviteOwner(ctx context.Context, request api.AdminInviteOwnerRequestObject) (api.AdminInviteOwnerResponseObject, error) {
	if _, err := s.store.GetTenant(ctx, request.TenantId.String()); err != nil {
		return nil, notFoundIfNoRows(err)
	}
	invitation, err := s.invite(ctx, s.store, request.TenantId.String(), request.Body.Email, api.Owner)
	if err != nil {
		return nil, err
	}
	return api.AdminInviteOwner201JSONResponse(toInvitation(invitation)), nil
}

func (s *Server) invite(ctx context.Context, q db.Querier, tenantID string, email openapi_types.Email, role api.Role) (db.Invitation, error) {
	invitation, err := q.CreateInvitation(ctx, db.CreateInvitationParams{
		ID: newID(), TenantID: tenantID, Email: auth.NormalizeEmail(string(email)), Role: string(role),
		CreatedBy: caller(ctx).user.ID, CreatedAt: store.Millis(s.now()),
	})
	if isNoRows(err) {
		return invitation, errInvitationExists
	}
	return invitation, err
}

func (s *Server) GetTenant(ctx context.Context, request api.GetTenantRequestObject) (api.GetTenantResponseObject, error) {
	tenant, err := s.store.GetTenant(ctx, request.TenantId.String())
	if err != nil {
		return nil, notFoundIfNoRows(err)
	}
	return api.GetTenant200JSONResponse(toTenant(tenant)), nil
}

func (s *Server) UpdateTenant(ctx context.Context, request api.UpdateTenantRequestObject) (api.UpdateTenantResponseObject, error) {
	name, err := requiredText("/name", request.Body.Name)
	if err != nil {
		return nil, err
	}
	tenant, err := s.store.UpdateTenant(ctx, db.UpdateTenantParams{
		ID: request.TenantId.String(), Name: name, Address: request.Body.Address, Email: (*string)(request.Body.Email),
		Phone: request.Body.Phone, RegistrationNumber: request.Body.RegistrationNumber,
	})
	if err != nil {
		return nil, notFoundIfNoRows(err)
	}
	return api.UpdateTenant200JSONResponse(toTenant(tenant)), nil
}

func (s *Server) ListMembers(ctx context.Context, request api.ListMembersRequestObject) (api.ListMembersResponseObject, error) {
	rows, err := s.store.ListMembers(ctx, request.TenantId.String())
	if err != nil {
		return nil, err
	}
	members := api.ListMembers200JSONResponse{}
	for _, row := range rows {
		members = append(members, api.Member{User: toUser(row.User), Role: api.Role(row.Role), JoinedAt: store.Time(row.JoinedAt)})
	}
	return members, nil
}

func (s *Server) UpdateMember(ctx context.Context, request api.UpdateMemberRequestObject) (api.UpdateMemberResponseObject, error) {
	tenantID, userID := request.TenantId.String(), request.UserId.String()
	var row db.GetMemberRow
	err := s.store.InTx(ctx, func(q db.Querier) error {
		var err error
		if row, err = q.GetMember(ctx, db.GetMemberParams{TenantID: tenantID, UserID: userID}); err != nil {
			return notFoundIfNoRows(err)
		}
		if request.Body.Role != api.Owner {
			if err := requireOtherOwner(ctx, q, tenantID, userID); err != nil {
				return err
			}
		}
		return q.SetMembership(ctx, db.SetMembershipParams{TenantID: tenantID, UserID: userID, Role: string(request.Body.Role), JoinedAt: row.JoinedAt})
	})
	if err != nil {
		return nil, err
	}
	return api.UpdateMember200JSONResponse{User: toUser(row.User), Role: request.Body.Role, JoinedAt: store.Time(row.JoinedAt)}, nil
}

func (s *Server) RemoveMember(ctx context.Context, request api.RemoveMemberRequestObject) (api.RemoveMemberResponseObject, error) {
	tenantID, userID := request.TenantId.String(), request.UserId.String()
	if p := caller(ctx); p.role != api.Owner && p.user.ID != userID {
		return nil, errForbidden
	}
	err := s.store.InTx(ctx, func(q db.Querier) error {
		if _, err := q.GetMemberRole(ctx, db.GetMemberRoleParams{TenantID: tenantID, UserID: userID}); err != nil {
			return notFoundIfNoRows(err)
		}
		if err := requireOtherOwner(ctx, q, tenantID, userID); err != nil {
			return err
		}
		// Otherwise the tokens would work again if the person is invited later.
		if err := q.DeleteApiTokensOfUser(ctx, db.DeleteApiTokensOfUserParams{TenantID: tenantID, CreatedBy: userID}); err != nil {
			return err
		}
		return q.DeleteMembership(ctx, db.DeleteMembershipParams{TenantID: tenantID, UserID: userID})
	})
	if err != nil {
		return nil, err
	}
	return api.RemoveMember204Response{}, nil
}

func requireOtherOwner(ctx context.Context, q db.Querier, tenantID, userID string) error {
	n, err := q.CountOtherOwners(ctx, db.CountOtherOwnersParams{TenantID: tenantID, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return errLastOwner
	}
	return nil
}

func (s *Server) ListInvitations(ctx context.Context, request api.ListInvitationsRequestObject) (api.ListInvitationsResponseObject, error) {
	rows, err := s.store.ListInvitations(ctx, request.TenantId.String())
	if err != nil {
		return nil, err
	}
	invitations := api.ListInvitations200JSONResponse{}
	for _, row := range rows {
		invitations = append(invitations, toInvitation(row))
	}
	return invitations, nil
}

func (s *Server) CreateInvitation(ctx context.Context, request api.CreateInvitationRequestObject) (api.CreateInvitationResponseObject, error) {
	tenantID := request.TenantId.String()
	var invitation db.Invitation
	err := s.store.InTx(ctx, func(q db.Querier) error {
		email := auth.NormalizeEmail(string(request.Body.Email))
		n, err := q.CountMembersByEmail(ctx, db.CountMembersByEmailParams{TenantID: tenantID, Email: &email})
		if err != nil {
			return err
		}
		if n > 0 {
			return newProblem(http.StatusConflict, "already_member", "A user with this email address is already a member.")
		}
		invitation, err = s.invite(ctx, q, tenantID, request.Body.Email, request.Body.Role)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.CreateInvitation201JSONResponse(toInvitation(invitation)), nil
}

func (s *Server) DeleteInvitation(ctx context.Context, request api.DeleteInvitationRequestObject) (api.DeleteInvitationResponseObject, error) {
	n, err := s.store.DeleteInvitation(ctx, db.DeleteInvitationParams{TenantID: request.TenantId.String(), ID: request.InvitationId.String()})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errNotFound
	}
	return api.DeleteInvitation204Response{}, nil
}

func (s *Server) ListApiTokens(ctx context.Context, request api.ListApiTokensRequestObject) (api.ListApiTokensResponseObject, error) {
	rows, err := s.store.ListApiTokens(ctx, request.TenantId.String())
	if err != nil {
		return nil, err
	}
	tokens := api.ListApiTokens200JSONResponse{}
	for _, row := range rows {
		tokens = append(tokens, toAPIToken(row))
	}
	return tokens, nil
}

func (s *Server) CreateApiToken(ctx context.Context, request api.CreateApiTokenRequestObject) (api.CreateApiTokenResponseObject, error) {
	name, err := requiredText("/name", request.Body.Name)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var expiresAt *int64
	if t := request.Body.ExpiresAt; t != nil {
		if !t.After(now) {
			return nil, invalidField("/expiresAt", "in_past", "Must be in the future.")
		}
		ms := store.Millis(*t)
		expiresAt = &ms
	}
	access := api.Api
	if request.Body.Access != nil {
		access = *request.Body.Access
	}
	secret := "cn_" + auth.NewSecret()
	row, err := s.store.CreateApiToken(ctx, db.CreateApiTokenParams{
		ID: newID(), TenantID: request.TenantId.String(), Name: name, Role: string(request.Body.Role), Access: string(access),
		TokenHash: auth.Hash(secret), CreatedBy: caller(ctx).user.ID, CreatedAt: store.Millis(now), ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, err
	}
	t := toAPIToken(row)
	return api.CreateApiToken201JSONResponse{
		Id: t.Id, Name: t.Name, Role: t.Role, Access: t.Access, CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, Secret: secret,
	}, nil
}

func (s *Server) DeleteApiToken(ctx context.Context, request api.DeleteApiTokenRequestObject) (api.DeleteApiTokenResponseObject, error) {
	n, err := s.store.DeleteApiToken(ctx, db.DeleteApiTokenParams{TenantID: request.TenantId.String(), ID: request.ApiTokenId.String()})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errNotFound
	}
	return api.DeleteApiToken204Response{}, nil
}

// requiredText trims a text and rejects it if nothing is left.
func requiredText(pointer, value string) (string, error) {
	if value = strings.TrimSpace(value); value == "" {
		return "", invalidField(pointer, "required", "Must not be blank.")
	}
	return value, nil
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

func notFoundIfNoRows(err error) error {
	if isNoRows(err) {
		return errNotFound
	}
	return err
}

func toEmail(address *string) *openapi_types.Email {
	if address == nil {
		return nil
	}
	email, err := api.Email(*address)
	if err != nil {
		return nil
	}
	return &email
}

func toUser(u db.User) api.User {
	name := u.Name
	if u.DisplayName != nil {
		name = *u.DisplayName
	}
	return api.User{Id: uuid.MustParse(u.ID), Name: name, Email: toEmail(u.Email)}
}

func toTenant(t db.Tenant) api.Tenant {
	return api.Tenant{
		Id: uuid.MustParse(t.ID), Name: t.Name, Address: t.Address, Email: toEmail(t.Email),
		Phone: t.Phone, RegistrationNumber: t.RegistrationNumber, CreatedAt: store.Time(t.CreatedAt),
	}
}

func toInvitation(i db.Invitation) api.Invitation {
	return api.Invitation{Id: uuid.MustParse(i.ID), Email: openapi_types.Email(i.Email), Role: api.Role(i.Role), CreatedAt: store.Time(i.CreatedAt)}
}

func toAPIToken(t db.ApiToken) api.ApiToken {
	return api.ApiToken{
		Id: uuid.MustParse(t.ID), Name: t.Name, Role: api.Role(t.Role), Access: api.ApiTokenAccess(t.Access), CreatedBy: uuid.MustParse(t.CreatedBy),
		CreatedAt: store.Time(t.CreatedAt), ExpiresAt: store.OptionalTime(t.ExpiresAt), LastUsedAt: store.OptionalTime(t.LastUsedAt),
	}
}
