package model

import "time"

type Course struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	Location  string    `db:"location"`
	CreatedAt time.Time `db:"created_at"`
}

type Tee struct {
	ID           int64   `db:"id"`
	CourseID     int64   `db:"course_id"`
	Name         string  `db:"name"`
	Gender       string  `db:"gender"` // M or F
	CourseRating float64 `db:"course_rating"`
	SlopeRating  int     `db:"slope_rating"`
	Par          int     `db:"par"`
}

type Hole struct {
	ID          int64 `db:"id"`
	TeeID       int64 `db:"tee_id"`
	Number      int   `db:"number"`
	Par         int   `db:"par"`
	StrokeIndex int   `db:"stroke_index"` // 1–18
}
