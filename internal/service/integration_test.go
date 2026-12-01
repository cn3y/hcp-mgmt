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

			// Training round on the back nine: simulated, nothing persisted as SD.
			scores := make([]int, 9)
			for h := range scores {
				scores[h] = 4
			}
			if _, err := roundSvc.Create(ctx, service.CreateRoundInput{
				PlayerID: player.ID, TeeID: tee.ID, Date: time.Now(),
				Type: model.RoundTypeTraining, HolesPlayed: 18, FirstHole: 10, GrossScores: make([]int, 18),
			}, currentHI); err == nil {
				t.Error("18-hole round starting at hole 10 accepted")
			}
			res, err := roundSvc.Create(ctx, service.CreateRoundInput{
				PlayerID: player.ID, TeeID: tee.ID, Date: time.Now(),
				Type: model.RoundTypeTraining, HolesPlayed: 9, FirstHole: 10, GrossScores: scores,
			}, currentHI)
			if err != nil {
				t.Fatalf("training round: %v", err)
			}
			backScores, err := rounds.GetHoleScores(ctx, res.Round.ID)
			if err != nil || len(backScores) != 9 || backScores[0].HoleNumber != 10 || backScores[8].HoleNumber != 18 {
				t.Fatalf("back-nine hole scores = %+v (err %v), want holes 10–18", backScores, err)
			}
			if res.Round.ScoreDiff != nil {
				t.Error("training round stored a score differential")
			}
			if sds, _ := hcpRepo.GetRecentSDs(ctx, player.ID, 20); len(sds) != 3 {
				t.Errorf("training round changed SD count to %d", len(sds))
			}

			// Deleting a training round leaves the handicap untouched.
			if _, err := roundSvc.Delete(ctx, res.Round.ID); err != nil {
				t.Fatalf("delete training round: %v", err)
			}
			if sds, _ := hcpRepo.GetRecentSDs(ctx, player.ID, 20); len(sds) != 3 {
				t.Errorf("deleting training round changed SD count to %d", len(sds))
			}

			// A much better 4th round lowers the HI; deleting it must restore
			// the history exactly as if it had never been entered.
			best := make([]int, 18)
			for h := range best {
				best[h] = 4
			}
			res, err = roundSvc.Create(ctx, service.CreateRoundInput{
				PlayerID: player.ID, TeeID: tee.ID,
				Date: time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC),
				Type: model.RoundTypeHCP, HolesPlayed: 18, GrossScores: best,
			}, currentHI)
			if err != nil {
				t.Fatalf("4th round: %v", err)
			}
			if res.NewHI == nil || *res.NewHI >= hi.HandicapIndex {
				t.Fatalf("4th round did not lower HI: %v (was %v)", res.NewHI, hi.HandicapIndex)
			}
			if n, err := courses.CountRounds(ctx, course.ID); err != nil || n != 4 {
				t.Fatalf("count rounds: n=%d err=%v", n, err)
			}
			if _, err := roundSvc.Delete(ctx, res.Round.ID); err != nil {
				t.Fatalf("delete 4th round: %v", err)
			}
			rebuilt, err := hcpRepo.GetCurrentHI(ctx, player.ID)
			if err != nil || rebuilt == nil || rebuilt.HandicapIndex != hi.HandicapIndex {
				t.Fatalf("rebuilt HI = %v (err %v), want %v", rebuilt, err, hi.HandicapIndex)
			}
			history, _ := hcpRepo.GetHistory(ctx, player.ID)
			if len(history) != 1 || history[0].CalculatedAt.Day() != 3 {
				t.Errorf("rebuilt history = %+v, want one entry dated with round 3", history)
			}

			// With only two HCP rounds left there is no Handicap Index.
			all, _ = rounds.GetAll(ctx, player.ID)
			if _, err := roundSvc.Delete(ctx, all[0].ID); err != nil {
				t.Fatalf("delete round: %v", err)
			}
			if cur, _ := hcpRepo.GetCurrentHI(ctx, player.ID); cur != nil {
				t.Errorf("HI %v left after dropping below 3 rounds", cur.HandicapIndex)
			}
			if sds, _ := hcpRepo.GetRecentSDs(ctx, player.ID, 20); len(sds) != 2 {
				t.Errorf("SDs after delete = %d, want 2", len(sds))
			}

			// Courses with rounds cannot be deleted; without rounds the
			// tees and holes go with the course.
			if err := courses.Delete(ctx, course.ID); err == nil {
				t.Fatal("course with rounds deleted")
			}
			all, _ = rounds.GetAll(ctx, player.ID)
			for _, rd := range all {
				if _, err := roundSvc.Delete(ctx, rd.ID); err != nil {
					t.Fatalf("delete round %d: %v", rd.ID, err)
				}
			}
			if err := courses.Delete(ctx, course.ID); err != nil {
				t.Fatalf("delete course: %v", err)
			}
			if tees, _ := courses.GetTeesByCourse(ctx, course.ID); len(tees) != 0 {
				t.Errorf("%d tees left after course delete", len(tees))
			}
			if holes, _ := courses.GetHolesByTee(ctx, tee.ID); len(holes) != 0 {
				t.Errorf("%d holes left after course delete", len(holes))
			}
		})
	}
}
