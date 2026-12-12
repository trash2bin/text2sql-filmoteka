package exec_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"safe-text2sql/internal/exec"
)

// Пул не соединяется с СУБД: pgxpool открывает соединения по требованию,
// поэтому проверка параметров обходится без стенда.
func lazyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://exec:exec@127.0.0.1:1/filmoteka?sslmode=disable")
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func validOptions(t *testing.T) exec.Options {
	t.Helper()
	return exec.Options{
		Pool:        lazyPool(t),
		Timeout:     time.Second,
		LockTimeout: time.Second,
		WorkMemKB:   1024,
		SearchPath:  "api, pg_catalog",
		MaxRows:     10,
		MaxBytes:    1024,
	}
}

func TestNew(t *testing.T) {
	if _, err := exec.New(validOptions(t)); err != nil {
		t.Fatalf("корректные параметры отвергнуты: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*exec.Options)
	}{
		{"nil pool", func(options *exec.Options) { options.Pool = nil }},
		{"zero max rows", func(options *exec.Options) { options.MaxRows = 0 }},
		{"negative max rows", func(options *exec.Options) { options.MaxRows = -1 }},
		{"zero max bytes", func(options *exec.Options) { options.MaxBytes = 0 }},
		{"zero timeout", func(options *exec.Options) { options.Timeout = 0 }},
		{"timeout below a millisecond", func(options *exec.Options) { options.Timeout = 500 * time.Microsecond }},
		{"negative lock timeout", func(options *exec.Options) { options.LockTimeout = -time.Millisecond }},
		{"lock timeout below a millisecond", func(options *exec.Options) { options.LockTimeout = 999 * time.Microsecond }},
		{"zero work mem", func(options *exec.Options) { options.WorkMemKB = 0 }},
		{"empty search path", func(options *exec.Options) { options.SearchPath = "" }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			options := validOptions(t)
			test.mutate(&options)
			if _, err := exec.New(options); err == nil {
				t.Fatalf("некорректные параметры приняты: %s", test.name)
			}
		})
	}
}

func TestRole(t *testing.T) {
	cases := []struct {
		userID int
		want   string
	}{
		{1, "viewer_1"},
		{12, "viewer_12"},
		{0, "viewer_0"},
	}
	for _, test := range cases {
		t.Run(test.want, func(t *testing.T) {
			if got := exec.Role(test.userID); got != test.want {
				t.Fatalf("Role(%d) = %q, ожидалось %q", test.userID, got, test.want)
			}
		})
	}
}

func TestReason(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"permission denied", &pgconn.PgError{Code: "42501"}, "permission denied"},
		{"unknown table", &pgconn.PgError{Code: "42P01"}, "unknown table"},
		{"unknown column", &pgconn.PgError{Code: "42703"}, "unknown column"},
		{"unknown function", &pgconn.PgError{Code: "42883"}, "unknown function"},
		{"statement timeout", &pgconn.PgError{Code: "57014"}, "statement timeout"},
		{"invalid text representation", &pgconn.PgError{Code: "22P02"}, "type mismatch"},
		{"datatype mismatch", &pgconn.PgError{Code: "42804"}, "type mismatch"},
		{"cannot cast", &pgconn.PgError{Code: "42846"}, "type mismatch"},
		{"unique violation", &pgconn.PgError{Code: "23505"}, "constraint violation"},
		{"division by zero", &pgconn.PgError{Code: "22012"}, "invalid data"},
		{"syntax error", &pgconn.PgError{Code: "42601"}, "query rejected"},
		{"connection failure", &pgconn.PgError{Code: "08006"}, "query rejected"},
		{"wrapped pg error", fmt.Errorf("exec: query: %w", &pgconn.PgError{Code: "42501"}), "permission denied"},
		{"deadline", context.DeadlineExceeded, "timeout"},
		{"wrapped deadline", fmt.Errorf("exec: query: %w", context.DeadlineExceeded), "timeout"},
		{"plain error", errors.New("dial tcp 127.0.0.1:55432: connect: connection refused"), "database unavailable"},
		{"canceled", context.Canceled, "database unavailable"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := exec.Reason(test.err); got != test.want {
				t.Fatalf("Reason(%v) = %q, ожидалось %q", test.err, got, test.want)
			}
		})
	}
}

// Номер пользователя приходит из запроса, поэтому нулевой и отрицательный
// отвергаются до обращения к СУБД: роли viewer_0 на стенде нет.
func TestQueryRejectsNonPositiveUser(t *testing.T) {
	runner, err := exec.New(validOptions(t))
	if err != nil {
		t.Fatalf("runner: %v", err)
	}
	for _, userID := range []int{0, -1} {
		if _, err := runner.Query(context.Background(), userID, "SELECT 1"); err == nil {
			t.Fatalf("запрос принят для user_id=%d", userID)
		}
	}
}
