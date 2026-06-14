package model

import "time"

type HandicapHistory struct {
	ID            int64     `db:"id"`
	PlayerID      int64     `db:"player_id"`
	HandicapIndex float64   `db:"handicap_index"`
	LowHcpIndex   float64   `db:"low_hcp_index"`
	CalculatedAt  time.Time `db:"calculated_at"`
}

type ScoreDifferential struct {
	ID            int64     `db:"id"`
	RoundID       int64     `db:"round_id"`
	PlayerID      int64     `db:"player_id"`
	Value         float64   `db:"value"`
	IsHCPRelevant bool      `db:"is_hcp_relevant"`
	CalculatedAt  time.Time `db:"calculated_at"`
}
