package service_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/cn3y/hcp-mgmt/internal/db"
	"github.com/cn3y/hcp-mgmt/internal/model"
	"github.com/cn3y/hcp-mgmt/internal/repository"
	"github.com/cn3y/hcp-mgmt/internal/service"
)

// testDrivers returns the databases to run integration tests against.
// SQLite always runs; PostgreSQL runs when TEST_POSTGRES_URL is set, e.g.
//
//	TEST_POSTGRES_URL=postgres://hcp@localhost:5432/hcp_test?sslmode=disable go test ./...
//
// WARNING: the PostgreSQL database is wiped (schema "public" is dropped).
func testDrivers(t *testing.T) map[string]func(t *testing.T) *sqlx.DB {
	drivers := map[string]func(t *testing.T) *sqlx.DB{
		"sqlite": func(t *testing.T) *sqlx.DB {
			t.Setenv("DB_DRIVER", "sqlite")
			t.Setenv("DATABASE_URL", filepath.Join(t.TempDir(), "test.db"))
			return open(t)
		},
	}
	if url := os.Getenv("TEST_POSTGRES_URL"); url != "" {
		drivers["postgres"] = func(t *testing.T) *sqlx.DB {
			t.Setenv("DB_DRIVER", "postgres")
			t.Setenv("DATABASE_URL", url)
			reset := sqlx.MustOpen("pgx", url)
			reset.MustExec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`)
			reset.Close()
			return open(t)
		}
	} else {
		t.Log("TEST_POSTGRES_URL not set, skipping PostgreSQL")
	}
	return drivers
}

func open(t *testing.T) *sqlx.DB {
	t.Helper()
	database, err := db.Open()
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestRoundLifecycle(t *testing.T) {
	for name, openDB := range testDrivers(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			database := openDB(t)

			players := repository.NewPlayerRepository(database)
			courses := repository.NewCourseRepository(database)
			rounds := repository.NewRoundRepository(database)
			hcpRepo := repository.NewHandicapRepository(database)
			hcpSvc := service.NewHandicapService(hcpRepo)
			roundSvc := service.NewRoundService(rounds, courses, hcpSvc)

			player, err := players.Create(ctx, "Chris")
			if err != nil || player.ID == 0 {
				t.Fatalf("create player: %v (id %v)", err, player)
			}
			course, err := courses.Create(ctx, "GC Test", "Berlin")
			if err != nil {
				t.Fatalf("create course: %v", err)
			}
			tee, err := courses.CreateTee(ctx, model.Tee{
				CourseID: course.ID, Name: "Gelb", Gender: "M",
				CourseRating: 71.2, SlopeRating: 128, Par: 72,
			})
			if err != nil {
				t.Fatalf("create tee: %v", err)
			}
			if tee.CourseRating != 71.2 {
				t.Errorf("course rating round-trip = %v, want 71.2", tee.CourseRating)
			}

			holes := make([]model.Hole, 18)
			for i := range holes {
				holes[i] = model.Hole{TeeID: tee.ID, Number: i + 1, Par: 4, StrokeIndex: i + 1}
			}
			if err := courses.UpsertHoles(ctx, holes); err != nil {
				t.Fatalf("upsert holes: %v", err)
			}
			holes[0].Par = 5 // upsert must update, not duplicate
			if err := courses.UpsertHoles(ctx, holes[:1]); err != nil {
				t.Fatalf("re-upsert holes: %v", err)
			}
			got, _ := courses.GetHolesByTee(ctx, tee.ID)
			if len(got) != 18 || got[0].Par != 5 {
				t.Fatalf("holes after upsert: n=%d par1=%d", len(got), got[0].Par)
			}

			// Unknown foreign key must be rejected on both databases.
			if _, err := courses.CreateTee(ctx, model.Tee{CourseID: 9999, Name: "X", Gender: "M", CourseRating: 70, SlopeRating: 120, Par: 72}); err == nil {
				t.Error("tee with unknown course accepted")
			}

			// Three HCP rounds produce the first Handicap Index.
			currentHI := 54.0
			for i, gross := range []int{5, 6, 5} {
				scores := make([]int, 18)
				for h := range scores {
					scores[h] = gross
				}
				res, err := roundSvc.Create(ctx, service.CreateRoundInput{
					PlayerID: player.ID, TeeID: tee.ID,
					Date: time.Date(2026, 10, 1+i, 0, 0, 0, 0, time.UTC),
					Type: model.RoundTypeHCP, HolesPlayed: 18, GrossScores: scores,
				}, currentHI)
				if err != nil {
					t.Fatalf("round %d: %v", i+1, err)
				}
				if res.NewHI != nil {
					currentHI = *res.NewHI
				}
			}

			hi, err := hcpRepo.GetCurrentHI(ctx, player.ID)
			if err != nil || hi == nil {
				t.Fatalf("current HI: %v %v", hi, err)
			}
			if hi.HandicapIndex <= 0 || hi.HandicapIndex > 54 {
				t.Errorf("implausible HI %v", hi.HandicapIndex)
			}

			sds, err := hcpRepo.GetRecentSDs(ctx, player.ID, 20)
			if err != nil || len(sds) != 3 {
				t.Fatalf("recent SDs: n=%d err=%v", len(sds), err)
			}
			if !sds[0].IsHCPRelevant {
				t.Error("IsHCPRelevant lost in round-trip")
			}

			all, err := rounds.GetAll(ctx, player.ID)
			if err != nil || len(all) != 3 {
				t.Fatalf("rounds: n=%d err=%v", len(all), err)
			}
			if all[0].CourseName != "GC Test" || all[0].Date.Day() != 3 {
				t.Errorf("latest round = %+v", all[0])
			}
			hs, err := rounds.GetHoleScores(ctx, all[0].ID)
			if err != nil || len(hs) != 18 {
				t.Fatalf("hole scores: n=%d err=%v", len(hs), err)
			}

			// Training round: simulated, nothing persisted as SD.
			scores := make([]int, 9)
			for h := range scores {
				scores[h] = 4
			}
			res, err := roundSvc.Create(ctx, service.CreateRoundInput{
				PlayerID: player.ID, TeeID: tee.ID, Date: time.Now(),
				Type: model.RoundTypeTraining, HolesPlayed: 9, GrossScores: scores,
			}, currentHI)
			if err != nil {
				t.Fatalf("training round: %v", err)
			}
			if res.Round.ScoreDiff != nil {
				t.Error("training round stored a score differential")
			}
			if sds, _ := hcpRepo.GetRecentSDs(ctx, player.ID, 20); len(sds) != 3 {
				t.Errorf("training round changed SD count to %d", len(sds))
			}
		})
	}
}
