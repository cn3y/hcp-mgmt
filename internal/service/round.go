package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/cn3y/hcp-mgmt/internal/model"
	"github.com/cn3y/hcp-mgmt/internal/repository"
)

type RoundService struct {
	roundRepo  *repository.RoundRepository
	courseRepo *repository.CourseRepository
	hcpSvc     *HandicapService
}

func NewRoundService(rr *repository.RoundRepository, cr *repository.CourseRepository, hs *HandicapService) *RoundService {
	return &RoundService{roundRepo: rr, courseRepo: cr, hcpSvc: hs}
}

func (s *RoundService) HcpSvc() *HandicapService { return s.hcpSvc }
func (s *RoundService) RoundRepo() *repository.RoundRepository { return s.roundRepo }

// InputError is a validation error whose message is safe to show to users.
// Any other error returned by the service is internal and must not be exposed.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

type CreateRoundInput struct {
	PlayerID    int64
	TeeID       int64
	Date        time.Time
	Type        model.RoundType
	HolesPlayed int
	FirstHole   int   // 1 (default) or 10 for a back-nine round
	GrossScores []int // index 0 = first hole played
}

// PlayedHoles returns the holes first..first+count-1 in order, or nil if one
// of them is not recorded for the tee yet.
func PlayedHoles(holes []model.Hole, first, count int) []model.Hole {
	byNumber := make(map[int]model.Hole, len(holes))
	for _, h := range holes {
		byNumber[h.Number] = h
	}
	played := make([]model.Hole, count)
	for i := range played {
		h, ok := byNumber[first+i]
		if !ok {
			return nil
		}
		played[i] = h
	}
	return played
}

type RoundResult struct {
	Round          *model.Round
	HoleScores     []model.HoleScore
	ScoreDiff      float64
	NewHI          *float64
	SimulatedHI    *float64 // only set for training rounds
}

func (s *RoundService) Create(ctx context.Context, input CreateRoundInput, currentHI float64) (*RoundResult, error) {
	if len(input.GrossScores) != input.HolesPlayed {
		return nil, &InputError{fmt.Sprintf("Erwartet %d Scores, erhalten %d.", input.HolesPlayed, len(input.GrossScores))}
	}
	first := input.FirstHole
	if first == 0 {
		first = 1
	}
	if first != 1 && !(first == 10 && input.HolesPlayed == 9) {
		return nil, &InputError{"Bei 9 Löchern bitte Front 9 oder Back 9 wählen."}
	}

	tee, err := s.courseRepo.GetTeeByID(ctx, input.TeeID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &InputError{"Abschlag nicht gefunden."}
	}
	if err != nil {
		return nil, fmt.Errorf("get tee: %w", err)
	}

	holes, err := s.courseRepo.GetHolesByTee(ctx, input.TeeID)
	if err != nil {
		return nil, fmt.Errorf("get holes: %w", err)
	}
	played := PlayedHoles(holes, first, input.HolesPlayed)
	if played == nil {
		return nil, &InputError{fmt.Sprintf("Für diesen Abschlag sind noch nicht alle Löcher %d–%d erfasst.", first, first+input.HolesPlayed-1)}
	}

	courseHC := CourseHandicap(currentHI, tee.SlopeRating, tee.CourseRating, tee.Par)

	// Compute adjusted scores and total AGS
	holeScoreModels := make([]model.HoleScore, input.HolesPlayed)
	totalAGS := 0
	for i := 0; i < input.HolesPlayed; i++ {
		h := played[i]
		adj := AdjustedGrossScore(input.GrossScores[i], h.Par, h.StrokeIndex, courseHC)
		holeScoreModels[i] = model.HoleScore{
			HoleNumber:    h.Number,
			GrossScore:    input.GrossScores[i],
			AdjustedScore: adj,
		}
		totalAGS += adj
	}

	// For 9-hole rounds: convert CR/Slope to 9-hole values (half of 18-hole)
	cr := tee.CourseRating
	slope := tee.SlopeRating
	if input.HolesPlayed == 9 {
		cr = cr / 2
	}

	sd := ScoreDifferential(totalAGS, cr, slope, 0)

	// For 9-hole rounds: add supplement to get 18-hole SD equivalent
	if input.HolesPlayed == 9 {
		sd = sd + NineHoleSupplement(currentHI)
		sd = roundTo1(sd)
	}

	round := model.Round{
		PlayerID:    input.PlayerID,
		TeeID:       input.TeeID,
		Date:        input.Date,
		Type:        input.Type,
		HolesPlayed: input.HolesPlayed,
	}

	if input.Type == model.RoundTypeHCP {
		round.ScoreDiff = &sd
	}

	roundID, err := s.roundRepo.Create(ctx, round)
	if err != nil {
		return nil, fmt.Errorf("create round: %w", err)
	}

	for i := range holeScoreModels {
		holeScoreModels[i].RoundID = roundID
	}
	if err := s.roundRepo.SaveHoleScores(ctx, holeScoreModels); err != nil {
		return nil, fmt.Errorf("save hole scores: %w", err)
	}

	savedRound, err := s.roundRepo.GetByID(ctx, roundID)
	if err != nil {
		return nil, err
	}

	result := &RoundResult{
		Round:      savedRound,
		HoleScores: holeScoreModels,
		ScoreDiff:  sd,
	}

	switch input.Type {
	case model.RoundTypeHCP:
		newHI, err := s.hcpSvc.Calculate(ctx, input.PlayerID, roundID, sd, currentHI)
		if err != nil {
			return nil, fmt.Errorf("calculate handicap: %w", err)
		}
		if newHI != nil {
			result.NewHI = &newHI.HandicapIndex
		}

	case model.RoundTypeTraining:
		simHI, ok, err := s.hcpSvc.Simulate(ctx, input.PlayerID, sd, currentHI)
		if err != nil {
			return nil, fmt.Errorf("simulate handicap: %w", err)
		}
		if ok {
			result.SimulatedHI = &simHI
		}
	}

	return result, nil
}

// Delete removes a round. Deleting an HCP round rebuilds the player's
// handicap history from the remaining HCP rounds. Returns sql.ErrNoRows
// (wrapped) if the round does not exist.
func (s *RoundService) Delete(ctx context.Context, id int64) (*model.Round, error) {
	round, err := s.roundRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get round: %w", err)
	}
	if err := s.roundRepo.Delete(ctx, id); err != nil {
		return nil, fmt.Errorf("delete round: %w", err)
	}
	if round.Type != model.RoundTypeHCP {
		return round, nil
	}
	rounds, err := s.roundRepo.GetHCPRoundsChronological(ctx, round.PlayerID)
	if err != nil {
		return nil, fmt.Errorf("get hcp rounds: %w", err)
	}
	if err := s.hcpSvc.Rebuild(ctx, round.PlayerID, rounds); err != nil {
		return nil, fmt.Errorf("rebuild handicap: %w", err)
	}
	return round, nil
}
