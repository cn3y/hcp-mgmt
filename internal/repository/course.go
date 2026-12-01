package repository

import (
	"context"

	"github.com/jmoiron/sqlx"

	"github.com/cn3y/hcp-mgmt/internal/model"
)

type CourseRepository struct {
	db queryer
}

func NewCourseRepository(db *sqlx.DB) *CourseRepository {
	return &CourseRepository{db: queryer{db}}
}

func (r *CourseRepository) GetAll(ctx context.Context) ([]model.Course, error) {
	var courses []model.Course
	err := r.db.SelectContext(ctx, &courses, `SELECT id, name, location, created_at FROM courses ORDER BY name`)
	return courses, err
}

func (r *CourseRepository) GetByID(ctx context.Context, id int64) (*model.Course, error) {
	var c model.Course
	err := r.db.GetContext(ctx, &c, `SELECT id, name, location, created_at FROM courses WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *CourseRepository) Create(ctx context.Context, name, location string) (*model.Course, error) {
	id, err := r.db.insertID(ctx, `INSERT INTO courses (name, location) VALUES (?, ?)`, name, location)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *CourseRepository) GetTeesByCourse(ctx context.Context, courseID int64) ([]model.Tee, error) {
	var tees []model.Tee
	err := r.db.SelectContext(ctx, &tees,
		`SELECT id, course_id, name, gender, course_rating, slope_rating, par FROM tees WHERE course_id = ? ORDER BY name`,
		courseID,
	)
	return tees, err
}

func (r *CourseRepository) GetTeeByID(ctx context.Context, id int64) (*model.Tee, error) {
	var t model.Tee
	err := r.db.GetContext(ctx, &t,
		`SELECT id, course_id, name, gender, course_rating, slope_rating, par FROM tees WHERE id = ?`, id,
	)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *CourseRepository) CreateTee(ctx context.Context, t model.Tee) (*model.Tee, error) {
	id, err := r.db.insertID(ctx,
		`INSERT INTO tees (course_id, name, gender, course_rating, slope_rating, par) VALUES (?, ?, ?, ?, ?, ?)`,
		t.CourseID, t.Name, t.Gender, t.CourseRating, t.SlopeRating, t.Par,
	)
	if err != nil {
		return nil, err
	}
	return r.GetTeeByID(ctx, id)
}

func (r *CourseRepository) GetHolesByTee(ctx context.Context, teeID int64) ([]model.Hole, error) {
	var holes []model.Hole
	err := r.db.SelectContext(ctx, &holes,
		`SELECT id, tee_id, number, par, stroke_index FROM holes WHERE tee_id = ? ORDER BY number`,
		teeID,
	)
	return holes, err
}

func (r *CourseRepository) UpsertHoles(ctx context.Context, holes []model.Hole) error {
	for _, h := range holes {
		_, err := r.db.ExecContext(ctx,
			`INSERT INTO holes (tee_id, number, par, stroke_index)
			 VALUES (?, ?, ?, ?)
			 ON CONFLICT(tee_id, number) DO UPDATE SET par=excluded.par, stroke_index=excluded.stroke_index`,
			h.TeeID, h.Number, h.Par, h.StrokeIndex,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// CountRounds returns how many rounds were played on any tee of the course.
func (r *CourseRepository) CountRounds(ctx context.Context, courseID int64) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n,
		`SELECT COUNT(*) FROM rounds r JOIN tees t ON t.id = r.tee_id WHERE t.course_id = ?`,
		courseID,
	)
	return n, err
}

// Delete removes a course; its tees and holes are removed via ON DELETE CASCADE.
// Fails with a foreign key error if rounds still reference one of its tees.
func (r *CourseRepository) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM courses WHERE id = ?`, id)
	return err
}
