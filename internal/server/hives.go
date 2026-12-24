package server

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"beekeeper/internal/api"
	"beekeeper/internal/store"
	"beekeeper/internal/store/db"
)

const defaultFramesPerLayer = 10

var errHiveInUse = newProblem(http.StatusConflict, "hive_in_use", "Another hive was split from or merged into this hive.")

// hiveContent is a hive as stored, without the fields common to all records.
type hiveContent struct {
	row        db.Hive
	placements []db.HivePlacement // ordered by time
}

func (s *Server) ListHives(ctx context.Context, request api.ListHivesRequestObject) (api.ListHivesResponseObject, error) {
	after, limit, err := pageAfter(request.Params.Cursor, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	page := api.ListHives200JSONResponse{}
	err = s.store.InReadTx(ctx, func(q db.Querier) error {
		rows, err := q.ListHives(ctx, db.ListHivesParams{
			TenantID: request.TenantId.String(), ApiaryID: optionalID(request.Params.ApiaryId), Status: (*string)(request.Params.Status),
			AfterName: after.Name, AfterID: after.ID, MaxRows: int64(limit) + 1,
		})
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			last := rows[limit-1].Hive
			page.NextCursor = encodeCursor(position{last.Name, last.ID})
		}
		all := make([]db.GetHiveRow, len(rows))
		for i, row := range rows {
			all[i] = db.GetHiveRow(row)
		}
		page.Items, err = toHives(ctx, q, all)
		return err
	})
	if err != nil {
		return nil, err
	}
	return page, nil
}

func (s *Server) GetHive(ctx context.Context, request api.GetHiveRequestObject) (api.GetHiveResponseObject, error) {
	var hive api.Hive
	err := s.store.InReadTx(ctx, func(q db.Querier) error {
		var err error
		hive, err = loadHive(ctx, q, request.TenantId.String(), request.HiveId.String())
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.GetHive200JSONResponse{Body: hive, Headers: api.GetHive200ResponseHeaders{ETag: etag(hive.Version)}}, nil
}

func (s *Server) CreateHive(ctx context.Context, request api.CreateHiveRequestObject) (api.CreateHiveResponseObject, error) {
	tenantID, body := request.TenantId.String(), request.Body
	var hive api.Hive
	var exists bool
	err := s.store.InTx(ctx, func(q db.Querier) error {
		var id string
		var err error
		if id, exists, err = s.addRecord(ctx, q, tenantID, api.RecordTypeHive, body.Id); err != nil {
			return err
		}
		if !exists {
			content, err := checkHive(ctx, q, tenantID, id, api.HiveInput{
				Name: body.Name, Kind: body.Kind, Status: body.Status, StatusChangedAt: body.StatusChangedAt,
				Placements: body.Placements, BroodSetup: body.BroodSetup, HoneySetup: body.HoneySetup,
				SplitFromHiveId: body.SplitFromHiveId, MergedIntoHiveId: body.MergedIntoHiveId, Notes: body.Notes,
			})
			if err != nil {
				return err
			}
			if err := q.CreateHive(ctx, db.CreateHiveParams(content.row)); err != nil {
				return err
			}
			if err := createPlacements(ctx, q, content.placements); err != nil {
				return err
			}
		}
		hive, err = loadHive(ctx, q, tenantID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if exists {
		return api.CreateHive200JSONResponse{Body: hive, Headers: api.CreateHive200ResponseHeaders{ETag: etag(hive.Version)}}, nil
	}
	return api.CreateHive201JSONResponse{Body: hive, Headers: api.CreateHive201ResponseHeaders{ETag: etag(hive.Version)}}, nil
}

func (s *Server) UpdateHive(ctx context.Context, request api.UpdateHiveRequestObject) (api.UpdateHiveResponseObject, error) {
	tenantID, id := request.TenantId.String(), request.HiveId.String()
	var hive api.Hive
	err := s.store.InTx(ctx, func(q db.Querier) error {
		current, err := q.GetHive(ctx, db.GetHiveParams{TenantID: tenantID, ID: id})
		if err != nil {
			return notFoundIfNoRows(err)
		}
		placements, err := q.ListPlacements(ctx, []string{id})
		if err != nil {
			return err
		}
		content, err := checkHive(ctx, q, tenantID, id, *request.Body)
		if err != nil {
			return err
		}
		changed := !reflect.DeepEqual(content, hiveContent{current.Hive, placements})
		if err := s.updateRecord(ctx, q, current.Record, request.Params.IfMatch, changed); err != nil {
			return err
		}
		if changed {
			h := content.row
			if err := q.UpdateHive(ctx, db.UpdateHiveParams{
				ID: h.ID, Name: h.Name, Kind: h.Kind, Status: h.Status, StatusChangedAt: h.StatusChangedAt, ApiaryID: h.ApiaryID,
				SplitFromHiveID: h.SplitFromHiveID, MergedIntoHiveID: h.MergedIntoHiveID,
				BroodFramesPerLayer: h.BroodFramesPerLayer, BroodInitialLayers: h.BroodInitialLayers, BroodInitialFrames: h.BroodInitialFrames,
				HoneyFramesPerLayer: h.HoneyFramesPerLayer, HoneyInitialLayers: h.HoneyInitialLayers, HoneyInitialFrames: h.HoneyInitialFrames,
				Notes: h.Notes,
			}); err != nil {
				return err
			}
			if err := q.DeletePlacements(ctx, id); err != nil {
				return err
			}
			if err := createPlacements(ctx, q, content.placements); err != nil {
				return err
			}
		}
		hive, err = loadHive(ctx, q, tenantID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return api.UpdateHive200JSONResponse{Body: hive, Headers: api.UpdateHive200ResponseHeaders{ETag: etag(hive.Version)}}, nil
}

func (s *Server) DeleteHive(ctx context.Context, request api.DeleteHiveRequestObject) (api.DeleteHiveResponseObject, error) {
	id := request.HiveId.String()
	err := s.deleteRecord(ctx, request.TenantId.String(), api.RecordTypeHive, request.HiveId, request.Params.IfMatch, func(q db.Querier) error {
		n, err := q.CountHivesReferringTo(ctx, &id)
		if err != nil {
			return err
		}
		if n > 0 {
			return errHiveInUse
		}
		if err := s.deleteInspectionsOf(ctx, q, id); err != nil {
			return err
		}
		return q.DeleteHive(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return api.DeleteHive204Response{}, nil
}

func createPlacements(ctx context.Context, q db.Querier, placements []db.HivePlacement) error {
	for _, p := range placements {
		if err := q.CreatePlacement(ctx, db.CreatePlacementParams(p)); err != nil {
			return err
		}
	}
	return nil
}

// checkHive checks the input, including references to other records, and returns
// the content to store.
func checkHive(ctx context.Context, q db.Querier, tenantID, id string, in api.HiveInput) (hiveContent, error) {
	var none hiveContent
	name, err := requiredText("/name", in.Name)
	if err != nil {
		return none, err
	}
	row := db.Hive{
		ID: id, TenantID: tenantID, Name: name, Kind: (*string)(in.Kind), Notes: optionalText(in.Notes),
		Status: string(in.Status), StatusChangedAt: store.OptionalMillis(in.StatusChangedAt),
		SplitFromHiveID: optionalID(in.SplitFromHiveId), MergedIntoHiveID: optionalID(in.MergedIntoHiveId),
	}

	switch active := in.Status == api.Active; {
	case active && in.StatusChangedAt != nil:
		return none, invalidField("/statusChangedAt", "not_allowed", "Not allowed for an active hive.")
	case !active && in.StatusChangedAt == nil:
		return none, invalidField("/statusChangedAt", "required", "Required unless the hive is active.")
	}
	switch merged := in.Status == api.Merged; {
	case merged && in.MergedIntoHiveId == nil:
		return none, invalidField("/mergedIntoHiveId", "required", "Required for a merged hive.")
	case !merged && in.MergedIntoHiveId != nil:
		return none, invalidField("/mergedIntoHiveId", "not_allowed", "Only allowed for a merged hive.")
	}
	for _, ref := range []struct {
		pointer string
		id      *string
	}{{"/splitFromHiveId", row.SplitFromHiveID}, {"/mergedIntoHiveId", row.MergedIntoHiveID}} {
		if ref.id == nil {
			continue
		}
		if *ref.id == id {
			return none, invalidField(ref.pointer, "self_reference", "A hive cannot refer to itself.")
		}
		if _, err := q.GetHive(ctx, db.GetHiveParams{TenantID: tenantID, ID: *ref.id}); isNoRows(err) {
			return none, invalidField(ref.pointer, "not_found", "There is no such hive.")
		} else if err != nil {
			return none, err
		}
	}

	if in.HoneySetup != nil && in.BroodSetup == nil {
		return none, invalidField("/broodSetup", "required", "Required together with honeySetup.")
	}
	if in.BroodSetup != nil {
		honey := api.SectionSetup{}
		if in.HoneySetup != nil {
			honey = *in.HoneySetup
		}
		row.BroodFramesPerLayer, row.BroodInitialLayers, row.BroodInitialFrames = setupColumns(*in.BroodSetup)
		row.HoneyFramesPerLayer, row.HoneyInitialLayers, row.HoneyInitialFrames = setupColumns(honey)
	}

	known := map[openapi_types.UUID]bool{}
	placements := make([]db.HivePlacement, 0, len(in.Placements))
	for i, p := range in.Placements {
		if !known[p.ApiaryId] {
			if _, err := q.GetApiary(ctx, db.GetApiaryParams{TenantID: tenantID, ID: p.ApiaryId.String()}); isNoRows(err) {
				return none, invalidField(fmt.Sprintf("/placements/%d/apiaryId", i), "not_found", "There is no such apiary.")
			} else if err != nil {
				return none, err
			}
			known[p.ApiaryId] = true
		}
		placement := db.HivePlacement{HiveID: id, Since: store.Millis(p.Since), ApiaryID: p.ApiaryId.String()}
		if slices.ContainsFunc(placements, func(other db.HivePlacement) bool { return other.Since == placement.Since }) {
			return none, invalidField(fmt.Sprintf("/placements/%d/since", i), "duplicate", "Another placement has the same time.")
		}
		placements = append(placements, placement)
	}
	slices.SortFunc(placements, func(a, b db.HivePlacement) int {
		if a.Since < b.Since {
			return -1
		}
		return 1
	})
	row.ApiaryID = placements[len(placements)-1].ApiaryID // the spec requires at least one
	return hiveContent{row, placements}, nil
}

func setupColumns(s api.SectionSetup) (framesPerLayer, layers, frames *int64) {
	perLayer := defaultFramesPerLayer
	if s.FramesPerLayer != nil {
		perLayer = *s.FramesPerLayer
	}
	return new(int64(perLayer)), new(int64(s.InitialLayers)), new(int64(s.InitialFrames))
}

func loadHive(ctx context.Context, q db.Querier, tenantID, id string) (api.Hive, error) {
	row, err := q.GetHive(ctx, db.GetHiveParams{TenantID: tenantID, ID: id})
	if err != nil {
		return api.Hive{}, notFoundIfNoRows(err)
	}
	hives, err := toHives(ctx, q, []db.GetHiveRow{row})
	if err != nil {
		return api.Hive{}, err
	}
	return hives[0], nil
}

// toHives loads what belongs to the hives in one go and converts them.
func toHives(ctx context.Context, q db.Querier, rows []db.GetHiveRow) ([]api.Hive, error) {
	hives := make([]api.Hive, 0, len(rows))
	if len(rows) == 0 {
		return hives, nil
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.Hive.ID
	}
	all, err := q.ListPlacements(ctx, ids)
	if err != nil {
		return nil, err
	}
	placements := map[string][]api.Placement{}
	for _, p := range all {
		placements[p.HiveID] = append(placements[p.HiveID], api.Placement{ApiaryId: uuid.MustParse(p.ApiaryID), Since: store.Time(p.Since)})
	}
	inspections, err := q.ListSectionEntries(ctx, ids) // oldest first
	if err != nil {
		return nil, err
	}
	brood, honey := map[string][]sectionEntry{}, map[string][]sectionEntry{}
	for _, i := range inspections {
		if i.HasBroodSection {
			brood[i.HiveID] = append(brood[i.HiveID], sectionEntry{
				layers: sum(i.BroodLayersAdded), frames: sum(i.BroodFoundationAdded, i.BroodDrawnAdded, i.BroodBroodAdded, i.BroodFoodAdded),
				explained: i.BroodDeviationReason != nil,
			})
		}
		if i.HasHoneySection {
			honey[i.HiveID] = append(honey[i.HiveID], sectionEntry{
				layers: sum(i.HoneyLayersAdded), frames: sum(i.HoneyFoundationAdded, i.HoneyDrawnAdded, i.HoneyHoneyAdded),
				explained: i.HoneyDeviationReason != nil,
			})
		}
	}
	for _, row := range rows {
		r, h := row.Record, row.Hive
		hive := api.Hive{
			Id: uuid.MustParse(r.ID), Version: r.Version,
			CreatedAt: store.Time(r.CreatedAt), CreatedBy: uuid.MustParse(r.CreatedBy),
			UpdatedAt: store.Time(r.UpdatedAt), UpdatedBy: uuid.MustParse(r.UpdatedBy),
			Name: h.Name, Kind: (*api.HiveKind)(h.Kind), Status: api.HiveStatus(h.Status), StatusChangedAt: store.OptionalTime(h.StatusChangedAt),
			ApiaryId: toOptionalID(&h.ApiaryID), Placements: placements[h.ID],
			SplitFromHiveId: toOptionalID(h.SplitFromHiveID), MergedIntoHiveId: toOptionalID(h.MergedIntoHiveID), Notes: h.Notes,
		}
		hive.BroodSetup, hive.BroodState = section(h.BroodFramesPerLayer, h.BroodInitialLayers, h.BroodInitialFrames, brood[h.ID])
		hive.HoneySetup, hive.HoneyState = section(h.HoneyFramesPerLayer, h.HoneyInitialLayers, h.HoneyInitialFrames, honey[h.ID])
		hives = append(hives, hive)
	}
	return hives, nil
}

// sectionEntry is what an inspection says about one section of a hive.
type sectionEntry struct {
	layers, frames int64
	explained      bool
}

// section returns the setup and the current state of a section, or nil if it is not
// tracked. The entries must be ordered by time.
func section(framesPerLayer, initialLayers, initialFrames *int64, entries []sectionEntry) (*api.SectionSetup, *api.SectionState) {
	if framesPerLayer == nil || initialLayers == nil || initialFrames == nil {
		return nil, nil
	}
	layers, frames, explained := *initialLayers, *initialFrames, false
	for _, e := range entries {
		layers += e.layers
		frames += e.frames
		explained = e.explained // only the latest entry counts
	}
	status := api.Unexplained
	switch {
	case layers < 0 || frames < 0: // an entry is missing or wrong
	case frames == layers**framesPerLayer:
		status = api.Ok
	case explained:
		status = api.Explained
	}
	return &api.SectionSetup{FramesPerLayer: toInt(framesPerLayer), InitialLayers: int(*initialLayers), InitialFrames: int(*initialFrames)},
		&api.SectionState{Layers: int(layers), Frames: int(frames), Status: status}
}

func sum(values ...*int64) int64 {
	var total int64
	for _, v := range values {
		if v != nil {
			total += *v
		}
	}
	return total
}
