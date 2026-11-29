package db

import (
	"path/filepath"
	"testing"
)

func TestOpenSQLiteEnforcesForeignKeys(t *testing.T) {
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DATABASE_URL", filepath.Join(t.TempDir(), "nested", "test.db"))

	database, err := Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer database.Close()
	database.SetMaxOpenConns(3) // pragmas must apply to every pooled connection

	for i := 0; i < 3; i++ {
		var fk int
		if err := database.Get(&fk, "PRAGMA foreign_keys"); err != nil {
			t.Fatal(err)
		}
		if fk != 1 {
			t.Fatalf("foreign_keys = %d, want 1", fk)
		}
	}

	_, err = database.Exec(`INSERT INTO tees (course_id, name, gender, course_rating, slope_rating, par) VALUES (999, 'X', 'M', 70, 120, 72)`)
	if err == nil {
		t.Fatal("insert with unknown course_id succeeded, want foreign key error")
	}
}

func TestSQLiteDSN(t *testing.T) {
	cases := map[string]string{
		"./data/hcp.db":            "./data/hcp.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)",
		"file:/data/x.db?mode=rwc": "file:/data/x.db?mode=rwc&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)",
	}
	for in, want := range cases {
		if got := sqliteDSN(in); got != want {
			t.Errorf("sqliteDSN(%q) = %q, want %q", in, got, want)
		}
	}
	if got := sqlitePath("file:/data/x.db?mode=rwc"); got != "/data/x.db" {
		t.Errorf("sqlitePath = %q", got)
	}
}
