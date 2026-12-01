package service

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/cn3y/hcp-mgmt/internal/model"
)

// HandicapRepo is the subset of repository.HandicapRepository used by this service.
type HandicapRepo interface {
	GetCurrentHI(ctx context.Context, playerID int64) (*model.HandicapHistory, error)
	GetRecentSDs(ctx context.Context, playerID int64, limit int) ([]model.ScoreDifferential, error)
	GetLowHI(ctx context.Context, playerID int64, since time.Time) (float64, error)
	GetAllTimeLowHI(ctx context.Context, playerID int64) (float64, bool, error)
	SaveScoreDifferential(ctx context.Context, sd model.ScoreDifferential) error
	SaveHandicapHistory(ctx context.Context, h model.HandicapHistory) (*model.HandicapHistory, error)
	GetHistory(ctx context.Context, playerID int64) ([]model.HandicapHistory, error)
	ClearPlayer(ctx context.Context, playerID int64) error
}

type HandicapService struct {
	repo HandicapRepo
}

func NewHandicapService(repo HandicapRepo) *HandicapService {
	return &HandicapService{repo: repo}
}

// AdjustedGrossScore calculates the Net Double Bogey cap for a hole.
// courseHC is the full Course Handicap for the player on this tee.
func AdjustedGrossScore(gross, holePar, strokeIndex, courseHC int) int {
	// Strokes the player receives on this hole
	strokes := 0
	if courseHC > 0 {
		if strokeIndex <= courseHC%18 {
			strokes = courseHC/18 + 1
		} else {
			strokes = courseHC / 18
		}
	} else if courseHC < 0 {
		// Plus-handicapper gives strokes back on low stroke-index holes
		if strokeIndex <= (-courseHC) {
			strokes = -1
		}
	}
	ndb := holePar + 2 + strokes
	if gross > ndb {
		return ndb
	}
	return gross
}

// CourseHandicap computes the Course Handicap for a tee.
// Formula: HI × (Slope / 113) + (CR - Par), rounded to nearest integer.
func CourseHandicap(hi float64, slope int, cr float64, par int) int {
	ch := hi*float64(slope)/113.0 + (cr - float64(par))
	return int(math.Round(ch))
}

// ScoreDifferential computes the score differential for a round.
// adjustedGrossScore is the sum of per-hole adjusted scores.
// pcc is the Playing Condition Calculation adjustment (usually 0 for club play).
func ScoreDifferential(adjustedGrossScore int, cr float64, slope int, pcc float64) float64 {
	sd := (113.0 / float64(slope)) * (float64(adjustedGrossScore) - cr - pcc)
	return roundTo1(sd)
}

// NineHoleSupplement returns the additive supplement for a 9-hole round
// to convert it to an 18-hole SD equivalent (DGV/WHS rule since April 2024).
//
// Source: 9-Loch-SD-Ergänzungstabelle (DGV). Verify exact values against the
// official table published at serviceportal.dgv-intranet.de.
func NineHoleSupplement(hi float64) float64 {
	// Clamp to valid range
	if hi > 54.0 {
		hi = 54.0
	}
	switch {
	case hi <= -5.0:
		return 18.4
	case hi <= -4.0:
		return 17.9
	case hi <= -3.0:
		return 17.4
	case hi <= -2.0:
		return 16.9
	case hi <= -1.0:
		return 16.4
	case hi <= 0.0:
		return 15.9
	case hi <= 1.0:
		return 15.4
	case hi <= 2.0:
		return 14.9
	case hi <= 3.0:
		return 14.4
	case hi <= 4.0:
		return 13.9
	case hi <= 5.0:
		return 13.4
	case hi <= 6.0:
		return 12.9
	case hi <= 7.0:
		return 12.4
	case hi <= 8.0:
		return 11.9
	case hi <= 9.0:
		return 11.4
	case hi <= 10.0:
		return 10.9
	case hi <= 11.0:
		return 10.4
	case hi <= 12.0:
		return 9.9
	case hi <= 13.0:
		return 9.4
	case hi <= 14.0:
		return 8.9
	case hi <= 15.0:
		return 8.4
	case hi <= 16.0:
		return 7.9
	case hi <= 17.0:
		return 7.4
	case hi <= 18.0:
		return 6.9
	case hi <= 19.0:
		return 6.4
	case hi <= 20.0:
		return 5.9
	case hi <= 21.0:
		return 5.4
	case hi <= 22.0:
		return 4.9
	case hi <= 23.0:
		return 4.4
	case hi <= 24.0:
		return 3.9
	case hi <= 25.0:
		return 3.4
	case hi <= 26.0:
		return 2.9
	case hi <= 27.0:
		return 2.4
	case hi <= 28.0:
		return 1.9
	case hi <= 29.0:
		return 1.4
	case hi <= 30.0:
		return 0.9
	case hi <= 31.0:
		return 0.4
	default:
		return 0.0
	}
}

// CalculateIndex computes the Handicap Index from a slice of score differentials.
// Uses best N of up to 20 according to WHS/DGV rules, multiplied by 0.96.
func CalculateIndex(sds []float64) (float64, bool) {
	n := numberOfBestDiffs(len(sds))
	if n == 0 {
		return 0, false // not enough rounds yet
	}
	sorted := make([]float64, len(sds))
	copy(sorted, sds)
	sort.Float64s(sorted)

	best := sorted[:n]
	sum := 0.0
	for _, v := range best {
		sum += v
	}
	avg := sum / float64(n)
	hi := roundTo1(avg * 0.96)

	// WHS max is 54.0
	if hi > 54.0 {
		hi = 54.0
	}
	return hi, true
}

// numberOfBestDiffs returns how many score differentials to use
// based on how many are available (WHS/DGV progressive table).
func numberOfBestDiffs(n int) int {
	switch {
	case n < 3:
		return 0
	case n <= 5:
		return 1
	case n <= 8:
		return 2
	case n <= 11:
		return 3
	case n <= 14:
		return 4
	case n <= 16:
		return 5
	case n <= 18:
		return 6
	case n == 19:
		return 7
	default:
		return 8
	}
}

// ApplyESR applies Exceptional Score Reduction.
// If the new SD is significantly below the HI at time of play, the HI is
// reduced by an additional 1 or 2 strokes.
func ApplyESR(hi, newSD, hiAtTimeOfPlay float64) float64 {
	diff := hiAtTimeOfPlay - newSD
	switch {
	case diff >= 10.0:
		return hi - 2.0
	case diff >= 7.0:
		return hi - 1.0
	default:
		return hi
	}
}

// ApplyCap applies the WHS Soft Cap and Hard Cap.
// Soft cap: increases above lowHI+4.4 are reduced by 50%.
// Hard cap: HI cannot exceed lowHI+9.4.
func ApplyCap(hi, lowHI float64) float64 {
	const softCapBuffer = 4.4
	const hardCapBuffer = 9.4

	softCap := lowHI + softCapBuffer
	hardCap := lowHI + hardCapBuffer

	if hi > hardCap {
		return hardCap
	}
	if hi > softCap {
		excess := hi - softCap
		hi = softCap + excess*0.5
	}
	return roundTo1(hi)
}

// Apply265Brake applies the DGV-specific 26.5 brake.
// Once a player has achieved an HI below 26.5, their HI can never exceed 26.5 again.
func Apply265Brake(hi float64, allTimeLow float64, hasAllTimeLow bool) float64 {
	if hasAllTimeLow && allTimeLow < 26.5 && hi > 26.5 {
		return 26.5
	}
	return hi
}

// Calculate computes and persists a new Handicap Index after a HCP-relevant round.
// roundID is the ID of the newly saved round.
// newSD is the score differential for the new round.
// hiAtTimeOfPlay is the player's HI when the round was played (for ESR check).
func (s *HandicapService) Calculate(ctx context.Context, playerID, roundID int64, newSD, hiAtTimeOfPlay float64) (*model.HandicapHistory, error) {
	return s.calculateAt(ctx, playerID, roundID, newSD, hiAtTimeOfPlay, time.Now())
}

// Rebuild discards a player's score differentials and handicap history and
// replays the given HCP rounds (oldest first) as if they had been entered in
// date order, timestamping each entry with the round date. The stored score
// differential of each round is reused.
func (s *HandicapService) Rebuild(ctx context.Context, playerID int64, rounds []model.Round) error {
	if err := s.repo.ClearPlayer(ctx, playerID); err != nil {
		return err
	}
	hi := 54.0
	for _, r := range rounds {
		if r.ScoreDiff == nil {
			continue
		}
		h, err := s.calculateAt(ctx, playerID, r.ID, *r.ScoreDiff, hi, r.Date)
		if err != nil {
			return err
		}
		if h != nil {
			hi = h.HandicapIndex
		}
	}
	return nil
}

// calculateAt is Calculate with an explicit timestamp for the new entries.
func (s *HandicapService) calculateAt(ctx context.Context, playerID, roundID int64, newSD, hiAtTimeOfPlay float64, now time.Time) (*model.HandicapHistory, error) {

	if err := s.repo.SaveScoreDifferential(ctx, model.ScoreDifferential{
		RoundID:       roundID,
		PlayerID:      playerID,
		Value:         newSD,
		IsHCPRelevant: true,
		CalculatedAt:  now,
	}); err != nil {
		return nil, err
	}

	sds, err := s.repo.GetRecentSDs(ctx, playerID, 20)
	if err != nil {
		return nil, err
	}

	values := make([]float64, len(sds))
	for i, sd := range sds {
		values[i] = sd.Value
	}

	hi, ok := CalculateIndex(values)
	if !ok {
		return nil, nil // not enough rounds yet
	}

	hi = ApplyESR(hi, newSD, hiAtTimeOfPlay)

	lowHI, err := s.repo.GetLowHI(ctx, playerID, now.AddDate(-1, 0, 0))
	if err != nil {
		return nil, err
	}

	hi = ApplyCap(hi, lowHI)

	allTimeLow, hasAllTimeLow, err := s.repo.GetAllTimeLowHI(ctx, playerID)
	if err != nil {
		return nil, err
	}
	hi = Apply265Brake(hi, allTimeLow, hasAllTimeLow)

	if hi < lowHI {
		lowHI = hi
	}

	return s.repo.SaveHandicapHistory(ctx, model.HandicapHistory{
		PlayerID:      playerID,
		HandicapIndex: hi,
		LowHcpIndex:   lowHI,
		CalculatedAt:  now,
	})
}

// Simulate computes a hypothetical Handicap Index for a training round
// without persisting anything.
func (s *HandicapService) Simulate(ctx context.Context, playerID int64, hypotheticalSD, currentHI float64) (float64, bool, error) {
	sds, err := s.repo.GetRecentSDs(ctx, playerID, 19) // max 19 so new one makes 20
	if err != nil {
		return 0, false, err
	}

	values := make([]float64, len(sds)+1)
	for i, sd := range sds {
		values[i] = sd.Value
	}
	values[len(sds)] = hypotheticalSD

	hi, ok := CalculateIndex(values)
	if !ok {
		return 0, false, nil
	}

	hi = ApplyESR(hi, hypotheticalSD, currentHI)

	lowHI, err := s.repo.GetLowHI(ctx, playerID, time.Now().AddDate(-1, 0, 0))
	if err != nil {
		return 0, false, err
	}

	hi = ApplyCap(hi, lowHI)

	allTimeLow, hasAllTimeLow, err := s.repo.GetAllTimeLowHI(ctx, playerID)
	if err != nil {
		return 0, false, err
	}
	hi = Apply265Brake(hi, allTimeLow, hasAllTimeLow)

	return hi, true, nil
}

func (s *HandicapService) GetHistory(ctx context.Context, playerID int64) ([]model.HandicapHistory, error) {
	return s.repo.GetHistory(ctx, playerID)
}

func RoundTo1(f float64) float64 {
	return math.Round(f*10) / 10
}

// keep unexported alias for internal use
func roundTo1(f float64) float64 { return RoundTo1(f) }
