package populate_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"go.laravel.com/db"

	"github.com/laragopher/populate"
)

func TestFrameworkSeedRunsPopulateSeeders(t *testing.T) {
	boom := errors.New("boom")
	client := newApp(t,
		populate.Seeder{Name: "users", Steps: []populate.Step{
			step("kept"),
			{Name: "skipped", Run: func(ctx context.Context) error {
				if err := insert(ctx, "lost"); err != nil {
					return err
				}

				return populate.Skip("savepoint")
			}},
		}},
		populate.Seeder{Name: "broken", Steps: []populate.Step{{Name: "fails", Run: func(context.Context) error { return boom }}}},
	)

	client.Seed("users")

	client.AssertDatabaseHas("things", db.Values{"name": "kept"}).AssertDatabaseMissing("things", db.Values{"name": "lost"})
	if err := client.Context().Err(); err != nil {
		t.Fatal(err)
	}
}

func TestFrameworkSeedCommandRunsPopulateSeeders(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{step("kept")}})

	client.Command("db:seed users").AssertSuccessful()

	client.AssertDatabaseHas("things", db.Values{"name": "kept"})
}

func TestFrameworkSeedReturnsTheFailure(t *testing.T) {
	boom := errors.New("boom")
	client := newApp(t, populate.Seeder{Name: "broken", Steps: []populate.Step{{Name: "fails", Run: func(context.Context) error { return boom }}}})

	client.Command("db:seed broken").AssertFailed()
}

func TestCallOutsideTheCommand(t *testing.T) {
	client := newApp(t)
	seeder := populate.Seeder{Name: "users", Before: func(context.Context) error { return populate.Skip("") }, Steps: []populate.Step{step("one")}}

	if err := populate.Call(client.Context(), seeder); err != nil {
		t.Fatal(err)
	}
	seeder.Before = nil
	if err := populate.Call(client.Context(), seeder); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("things", 1)
}

func TestCallOutsideTheCommandReturnsErrors(t *testing.T) {
	client := newApp(t)
	boom := errors.New("boom")

	err := populate.Call(client.Context(), populate.Seeder{Name: "users", Steps: []populate.Step{{Name: "one", Run: func(context.Context) error { return boom }}}})

	if !errors.Is(err, boom) {
		t.Errorf("Call() = %v, want boom", err)
	}
}

func TestProgressWithoutConsoleGoesToTheLog(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{step("kept")}})

	client.Seed("users")

	if !bytes.Contains(logged.Bytes(), []byte("level=INFO msg=\"kept  DONE\"")) {
		t.Errorf("log = %q", logged.String())
	}
}
