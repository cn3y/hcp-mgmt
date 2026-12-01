package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/cn3y/hcp-mgmt/internal/model"
)

type HandicapRepository struct {
	db queryer
}

func NewHandicapRepository(db *sqlx.DB) *HandicapRepository {
	return &HandicapRepository{db: queryer{db}}
}

func (r *HandicapRepository) GetCurrentHI(ctx context.Context, playerID int64) (*model.HandicapHistory, error) {
	var h model.HandicapHistory
	err := r.db.GetContext(ctx, &h,
		`SELECT id, player_id, handicap_index, low_hcp_index, calculated_at
		 FROM handicap_history WHERE player_id = ? ORDER BY calculated_at DESC, id DESC LIMIT 1`,
		playerID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (r *HandicapRepository) GetHistory(ctx context.Context, playerID int64) ([]model.HandicapHistory, error) {
	var history []model.HandicapHistory
	err := r.db.SelectContext(ctx, &history,
		`SELECT id, player_id, handicap_index, low_hcp_index, calculated_at
		 FROM handicap_history WHERE player_id = ? ORDER BY calculated_at DESC, id DESC`,
		playerID,
	)
	return history, err
}

// GetLowHI returns the lowest handicap index achieved in the last maxAge duration.
func (r *HandicapRepository) GetLowHI(ctx context.Context, playerID int64, since time.Time) (float64, error) {
	var low sql.NullFloat64
	err := r.db.GetContext(ctx, &low,
		`SELECT MIN(handicap_index) FROM handicap_history WHERE player_id = ? AND calculated_at >= ?`,
		playerID, since,
	)
	if err != nil || !low.Valid {
		return 54.0, err // WHS max = 54
	}
	return low.Float64, nil
}

// GetAllTimeLowHI returns the lowest handicap index ever recorded for the player.
func (r *HandicapRepository) GetAllTimeLowHI(ctx context.Context, playerID int64) (float64, bool, error) {
	var low sql.NullFloat64
	err := r.db.GetContext(ctx, &low,
		`SELECT MIN(handicap_index) FROM handicap_history WHERE player_id = ?`,
		playerID,
	)
	if err != nil || !low.Valid {
		return 0, false, err
	}
	return low.Float64, true, nil
}

func (r *HandicapRepository) SaveHandicapHistory(ctx context.Context, h model.HandicapHistory) (*model.HandicapHistory, error) {
	id, err := r.db.insertID(ctx,
		`INSERT INTO handicap_history (player_id, handicap_index, low_hcp_index, calculated_at)
		 VALUES (?, ?, ?, ?)`,
		h.PlayerID, h.HandicapIndex, h.LowHcpIndex, h.CalculatedAt,
	)
	if err != nil {
		return nil, err
	}
	h.ID = id
	return &h, nil
}

func (r *HandicapRepository) SaveScoreDifferential(ctx context.Context, sd model.ScoreDifferential) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO score_differentials (round_id, player_id, value, is_hcp_relevant, calculated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		sd.RoundID, sd.PlayerID, sd.Value, sd.IsHCPRelevant, sd.CalculatedAt,
	)
	return err
}

// GetRecentSDs returns the most recent HCP-relevant score differentials within the last 4 years.
func (r *HandicapRepository) GetRecentSDs(ctx context.Context, playerID int64, limit int) ([]model.ScoreDifferential, error) {
	cutoff := time.Now().AddDate(-4, 0, 0)
	var sds []model.ScoreDifferential
	err := r.db.SelectContext(ctx, &sds,
		`SELECT id, round_id, player_id, value, is_hcp_relevant, calculated_at
		 FROM score_differentials
		 WHERE player_id = ? AND is_hcp_relevant = ? AND calculated_at >= ?
		 ORDER BY calculated_at DESC, id DESC
		 LIMIT ?`,
		playerID, true, cutoff, limit,
	)
	return sds, err
}

// ClearPlayer deletes all score differentials and handicap history of a player.
func (r *HandicapRepository) ClearPlayer(ctx context.Context, playerID int64) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM score_differentials WHERE player_id = ?`, playerID); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM handicap_history WHERE player_id = ?`, playerID)
	return err
}
