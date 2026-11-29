package db

import (
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrationsFS embed.FS

func Open() (*sqlx.DB, error) {
	driver := os.Getenv("DB_DRIVER")
	if driver == "" {
		driver = "sqlite"
	}

	var (
		rawDB        *sql.DB
		err          error
		gooseDialect string
		driverName   string
		migrations   string
	)

	switch driver {
	case "sqlite":
		path := os.Getenv("DATABASE_URL")
		if path == "" {
			path = "./data/hcp.db"
		}
		if err := os.MkdirAll(filepath.Dir(sqlitePath(path)), 0o750); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
		driverName = "sqlite"
		gooseDialect = "sqlite3"
		migrations = "migrations/sqlite"
		rawDB, err = sql.Open(driverName, sqliteDSN(path))
	case "postgres":
		dsn := os.Getenv("DATABASE_URL")
		if dsn == "" {
			return nil, fmt.Errorf("DATABASE_URL required for postgres driver")
		}
		driverName = "pgx"
		gooseDialect = "postgres"
		migrations = "migrations/postgres"
		rawDB, err = sql.Open(driverName, dsn)
	default:
		return nil, fmt.Errorf("unknown DB_DRIVER %q: use 'sqlite' or 'postgres'", driver)
	}

	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	if err := rawDB.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}

	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect(gooseDialect); err != nil {
		return nil, fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.Up(rawDB, migrations); err != nil {
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	return sqlx.NewDb(rawDB, driverName), nil
}

// sqlitePragmas are applied to every pooled connection. SQLite does not
// enforce foreign keys unless asked to; busy_timeout avoids immediate
// "database is locked" errors under concurrent requests.
var sqlitePragmas = []string{
	"_pragma=foreign_keys(1)",
	"_pragma=busy_timeout(5000)",
}

// sqliteDSN appends the default pragmas to a SQLite path or DSN.
func sqliteDSN(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + strings.Join(sqlitePragmas, "&")
}

// sqlitePath strips an optional "file:" prefix and query string from a DSN.
func sqlitePath(dsn string) string {
	dsn = strings.TrimPrefix(dsn, "file:")
	if i := strings.IndexByte(dsn, '?'); i >= 0 {
		dsn = dsn[:i]
	}
	return dsn
}
