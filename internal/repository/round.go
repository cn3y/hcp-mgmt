package repository

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/cn3y/hcp-mgmt/internal/model"
)

type RoundRepository struct {
	db queryer
}

func NewRoundRepository(db *sqlx.DB) *RoundRepository {
	return &RoundRepository{db: queryer{db}}
}

func (r *RoundRepository) GetRecent(ctx context.Context, playerID int64, limit int) ([]model.Round, error) {
	var rounds []model.Round
	err := r.db.SelectContext(ctx, &rounds, `
		SELECT r.id, r.player_id, r.tee_id, r.date, r.type, r.holes_played, r.score_diff, r.created_at,
		       p.name AS player_name, c.name AS course_name, t.name AS tee_name,
		       t.course_rating, t.slope_rating, t.par
		FROM rounds r
		JOIN players p ON p.id = r.player_id
		JOIN tees t ON t.id = r.tee_id
		JOIN courses c ON c.id = t.course_id
		WHERE r.player_id = ?
		ORDER BY r.date DESC
		LIMIT ?`,
		playerID, limit,
	)
	return rounds, err
}

func (r *RoundRepository) GetAll(ctx context.Context, playerID int64) ([]model.Round, error) {
	var rounds []model.Round
	err := r.db.SelectContext(ctx, &rounds, `
		SELECT r.id, r.player_id, r.tee_id, r.date, r.type, r.holes_played, r.score_diff, r.created_at,
		       p.name AS player_name, c.name AS course_name, t.name AS tee_name,
		       t.course_rating, t.slope_rating, t.par
		FROM rounds r
		JOIN players p ON p.id = r.player_id
		JOIN tees t ON t.id = r.tee_id
		JOIN courses c ON c.id = t.course_id
		WHERE r.player_id = ?
		ORDER BY r.date DESC`,
		playerID,
	)
	return rounds, err
}

func (r *RoundRepository) GetByID(ctx context.Context, id int64) (*model.Round, error) {
	var round model.Round
	err := r.db.GetContext(ctx, &round, `
		SELECT r.id, r.player_id, r.tee_id, r.date, r.type, r.holes_played, r.score_diff, r.created_at,
		       p.name AS player_name, c.name AS course_name, t.name AS tee_name,
		       t.course_rating, t.slope_rating, t.par
		FROM rounds r
		JOIN players p ON p.id = r.player_id
		JOIN tees t ON t.id = r.tee_id
		JOIN courses c ON c.id = t.course_id
		WHERE r.id = ?`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return &round, nil
}

func (r *RoundRepository) Create(ctx context.Context, round model.Round) (int64, error) {
	return r.db.insertID(ctx,
		`INSERT INTO rounds (player_id, tee_id, date, type, holes_played, score_diff)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		round.PlayerID, round.TeeID, round.Date, string(round.Type), round.HolesPlayed, round.ScoreDiff,
	)
}

func (r *RoundRepository) SetScoreDiff(ctx context.Context, roundID int64, diff float64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE rounds SET score_diff = ? WHERE id = ?`, diff, roundID)
	return err
}

func (r *RoundRepository) SaveHoleScores(ctx context.Context, scores []model.HoleScore) error {
	for _, s := range scores {
		_, err := r.db.ExecContext(ctx,
			`INSERT INTO hole_scores (round_id, hole_number, gross_score, adjusted_score)
			 VALUES (?, ?, ?, ?)
			 ON CONFLICT(round_id, hole_number) DO UPDATE SET gross_score=excluded.gross_score, adjusted_score=excluded.adjusted_score`,
			s.RoundID, s.HoleNumber, s.GrossScore, s.AdjustedScore,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *RoundRepository) GetHoleScores(ctx context.Context, roundID int64) ([]model.HoleScore, error) {
	var scores []model.HoleScore
	err := r.db.SelectContext(ctx, &scores,
		`SELECT id, round_id, hole_number, gross_score, adjusted_score FROM hole_scores WHERE round_id = ? ORDER BY hole_number`,
		roundID,
	)
	return scores, err
}

func (r *RoundRepository) GetHCPRelevantSince(ctx context.Context, playerID int64, since time.Time) ([]model.Round, error) {
	var rounds []model.Round
	err := r.db.SelectContext(ctx, &rounds, `
		SELECT r.id, r.player_id, r.tee_id, r.date, r.type, r.holes_played, r.score_diff, r.created_at,
		       p.name AS player_name, c.name AS course_name, t.name AS tee_name,
		       t.course_rating, t.slope_rating, t.par
		FROM rounds r
		JOIN players p ON p.id = r.player_id
		JOIN tees t ON t.id = r.tee_id
		JOIN courses c ON c.id = t.course_id
		WHERE r.player_id = ? AND r.type = 'hcp' AND r.date >= ?
		ORDER BY r.date DESC`,
		playerID, since,
	)
	return rounds, err
}

// GetHCPRoundsChronological returns all HCP rounds of a player with a score
// differential, oldest first (same-day rounds in entry order).
func (r *RoundRepository) GetHCPRoundsChronological(ctx context.Context, playerID int64) ([]model.Round, error) {
	var rounds []model.Round
	err := r.db.SelectContext(ctx, &rounds, `
		SELECT r.id, r.player_id, r.tee_id, r.date, r.type, r.holes_played, r.score_diff, r.created_at,
		       p.name AS player_name, c.name AS course_name, t.name AS tee_name,
		       t.course_rating, t.slope_rating, t.par
		FROM rounds r
		JOIN players p ON p.id = r.player_id
		JOIN tees t ON t.id = r.tee_id
		JOIN courses c ON c.id = t.course_id
		WHERE r.player_id = ? AND r.type = 'hcp' AND r.score_diff IS NOT NULL
		ORDER BY r.date, r.id`,
		playerID,
	)
	return rounds, err
}

// Delete removes a round together with its hole scores and score differential.
func (r *RoundRepository) Delete(ctx context.Context, id int64) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM score_differentials WHERE round_id = ?`, id); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM rounds WHERE id = ?`, id)
	return err
}
