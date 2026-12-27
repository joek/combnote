package server

import (
	"context"
	"math"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/store/db"
)

func (s *Server) GetTreatmentEvaluation(ctx context.Context, request api.GetTreatmentEvaluationRequestObject) (api.GetTreatmentEvaluationResponseObject, error) {
	result := api.GetTreatmentEvaluation200JSONResponse{Before: []api.VarroaCount{}, During: []api.VarroaCount{}, After: []api.VarroaCount{}}
	err := s.store.InReadTx(ctx, func(q db.Querier) error {
		treatment, err := q.GetTreatment(ctx, db.GetTreatmentParams{TenantID: request.TenantId.String(), ID: request.TreatmentId.String()})
		if err != nil {
			return notFoundIfNoRows(err)
		}
		all, err := q.ListTreatmentsOfHive(ctx, treatment.Treatment.HiveID)
		if err != nil {
			return err
		}
		counts, err := q.ListVarroaCountsOfHive(ctx, treatment.Treatment.HiveID) // oldest first
		if err != nil {
			return err
		}
		phases := phasesOf(treatment.Treatment, all)
		for _, row := range counts {
			count := toVarroaCount(row.Record, row.VarroaCount)
			switch phases.of(row.VarroaCount) {
			case phaseBefore:
				result.Before = append(result.Before, count)
			case phaseDuring:
				result.During = append(result.During, count)
			case phaseAfter:
				result.After = append(result.After, count)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

type phase string

const (
	phaseBefore phase = "before"
	phaseDuring phase = "during"
	phaseAfter  phase = "after"
	phaseNone   phase = "none" // belongs to a neighbouring treatment
)

// phases are the periods in which varroa counts belong to a treatment. The rule is
// described in the API spec. api/testcases/treatment-phases.json holds test cases
// for all implementations of it.
type phases struct {
	from        int64 // when the previous treatments stopped working
	start       int64
	effectUntil int64
	to          int64 // when the next treatment started
}

// phasesOf calculates the phases of a treatment from all treatments of its hive.
func phasesOf(t db.Treatment, all []db.Treatment) phases {
	const never = math.MaxInt64
	orNever := func(v *int64) int64 {
		if v == nil {
			return never
		}
		return *v
	}
	p := phases{from: math.MinInt64, start: t.StartedAt, effectUntil: orNever(t.EffectUntil), to: never}
	for _, other := range all {
		if other.StartedAt < t.StartedAt {
			p.from = max(p.from, orNever(other.EffectUntil))
		}
		if other.StartedAt > t.StartedAt {
			p.to = min(p.to, other.StartedAt)
		}
	}
	return p
}

func (p phases) of(c db.VarroaCount) phase {
	start, end := c.CountedAt, c.CountedAt
	if c.PeriodStart != nil {
		start = *c.PeriodStart
	}
	within := func(from, to int64) bool { return start >= from && end <= to }
	switch {
	case end <= p.start:
		if within(p.from, p.start) {
			return phaseBefore
		}
		return phaseNone
	case start >= p.effectUntil:
		if within(p.effectUntil, p.to) {
			return phaseAfter
		}
		return phaseNone
	}
	return phaseDuring
}
