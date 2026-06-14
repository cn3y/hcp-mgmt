package model

import "time"

type RoundType string

const (
	RoundTypeHCP      RoundType = "hcp"
	RoundTypeTraining RoundType = "training"
)

type Round struct {
	ID          int64     `db:"id"`
	PlayerID    int64     `db:"player_id"`
	TeeID       int64     `db:"tee_id"`
	Date        time.Time `db:"date"`
	Type        RoundType `db:"type"`
	HolesPlayed int       `db:"holes_played"` // 9 or 18
	ScoreDiff   *float64  `db:"score_diff"`   // NULL for training rounds
	CreatedAt   time.Time `db:"created_at"`

	// Joined fields (not stored in rounds table)
	PlayerName   string `db:"player_name"`
	CourseName   string `db:"course_name"`
	TeeName      string `db:"tee_name"`
	CourseRating float64 `db:"course_rating"`
	SlopeRating  int    `db:"slope_rating"`
	Par          int    `db:"par"`
}

type HoleScore struct {
	ID            int64 `db:"id"`
	RoundID       int64 `db:"round_id"`
	HoleNumber    int   `db:"hole_number"`
	GrossScore    int   `db:"gross_score"`
	AdjustedScore int   `db:"adjusted_score"`
}
