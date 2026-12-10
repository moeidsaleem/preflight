// Package dbtest starts a throw-away Postgres 16 (testcontainers) with the core and platform
// migrations applied. Tests call Pool(t) and get a fresh schema copy via template databases.
package dbtest

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpg "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	once     sync.Once
	adminDS  string
	startErr error
	ctr      *tcpg.PostgresContainer
	counter  int
	mu       sync.Mutex
)

// MigrationsDir locates apps/api/db/migrations from this file.
func MigrationsDir() string {
	_, f, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(f), "..", "..", "..", "db", "migrations")
}

func start() {
	ctx := context.Background()
	defer func() {
		if r := recover(); r != nil {
			startErr = fmt.Errorf("docker unavailable: %v", r)
		}
	}()
	c, err := tcpg.Run(ctx, "postgres:16-alpine",
		tcpg.WithDatabase("postgres"), tcpg.WithUsername("preflight"), tcpg.WithPassword("preflight"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(90*time.Second)),
	)
	if err != nil {
		startErr = err
		return
	}
	ctr = c
	adminDS, startErr = c.ConnectionString(ctx, "sslmode=disable")
	if startErr != nil {
		return
	}
	// Build a template database once with every migration applied.
	admin, err := sql.Open("pgx", adminDS)
	if err != nil {
		startErr = err
		return
	}
	defer func() { _ = admin.Close() }()
	if _, err = admin.Exec(`CREATE DATABASE tmpl`); err != nil {
		startErr = err
		return
	}
	tdb, err := sql.Open("pgx", withDB(adminDS, "tmpl"))
	if err != nil {
		startErr = err
		return
	}
	defer func() { _ = tdb.Close() }()
	goose.SetBaseFS(nil)
	_ = goose.SetDialect("postgres")
	goose.SetLogger(goose.NopLogger())
	startErr = goose.Up(tdb, MigrationsDir())
}

func withDB(ds, db string) string {
	// ds looks like postgres://u:p@host:port/postgres?sslmode=disable
	for i := len(ds) - 1; i >= 0; i-- {
		if ds[i] == '/' {
			rest := ds[i+1:]
			q := ""
			for j := 0; j < len(rest); j++ {
				if rest[j] == '?' {
					q = rest[j:]
					break
				}
			}
			return ds[:i+1] + db + q
		}
	}
	return ds
}

// Pool returns a pool on a fresh database cloned from the migrated template. The test is skipped
// (loudly) when Docker is unavailable, unless PREFLIGHT_REQUIRE_DOCKER=1 in which case it fails.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	once.Do(start)
	if startErr != nil {
		if os.Getenv("PREFLIGHT_REQUIRE_DOCKER") == "1" {
			t.Fatalf("postgres testcontainer unavailable: %v", startErr)
		}
		t.Skipf("SKIPPED (not run): postgres testcontainer unavailable: %v", startErr)
	}
	mu.Lock()
	counter++
	name := fmt.Sprintf("t%d_%d", time.Now().UnixNano()%1_000_000, counter)
	mu.Unlock()
	admin, err := sql.Open("pgx", adminDS)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close() }()
	if _, err = admin.Exec(fmt.Sprintf(`CREATE DATABASE %s TEMPLATE tmpl`, name)); err != nil {
		t.Fatalf("clone template: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), withDB(adminDS, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Empty returns the connection string of a new database with nothing in it, for tests that restore a dump.
func Empty(t testing.TB) string {
	t.Helper()
	_ = Pool(t) // starts the container, or skips
	mu.Lock()
	counter++
	name := fmt.Sprintf("e%d_%d", time.Now().UnixNano()%1_000_000, counter)
	mu.Unlock()
	admin, err := sql.Open("pgx", adminDS)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close() }()
	if _, err = admin.Exec(`CREATE DATABASE ` + name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	return withDB(adminDS, name)
}

// DSN returns the connection string of a fresh clone (for code that needs LISTEN on its own conn).
func DSN(t testing.TB, pool *pgxpool.Pool) string {
	return pool.Config().ConnString()
}

// Terminate stops the container; call from TestMain.
func Terminate() {
	if ctr != nil {
		_ = ctr.Terminate(context.Background())
	}
}
