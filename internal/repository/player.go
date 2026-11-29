package repository

import (
	"context"

	"github.com/jmoiron/sqlx"

	"github.com/cn3y/hcp-mgmt/internal/model"
)

type PlayerRepository struct {
	db queryer
}

func NewPlayerRepository(db *sqlx.DB) *PlayerRepository {
	return &PlayerRepository{db: queryer{db}}
}

func (r *PlayerRepository) GetAll(ctx context.Context) ([]model.Player, error) {
	var players []model.Player
	err := r.db.SelectContext(ctx, &players, `SELECT id, name, created_at FROM players ORDER BY name`)
	return players, err
}

func (r *PlayerRepository) GetByID(ctx context.Context, id int64) (*model.Player, error) {
	var p model.Player
	err := r.db.GetContext(ctx, &p, `SELECT id, name, created_at FROM players WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PlayerRepository) Create(ctx context.Context, name string) (*model.Player, error) {
	id, err := r.db.insertID(ctx, `INSERT INTO players (name) VALUES (?)`, name)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}
