package populate_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/laragopher/populate"
)

// recorder returns a step that appends its name to log when it runs.
func recorder(log *[]string, name string) populate.Step {
	return populate.Step{Name: name, Run: func(context.Context) error {
		*log = append(*log, name)

		return nil
	}}
}

func TestRunsBeforeStepsAndAfterInOrder(t *testing.T) {
	var log []string
	phase := func(name string) func(context.Context) error {
		return func(context.Context) error {
			log = append(log, name)

			return nil
		}
	}
	client := newApp(t, populate.Seeder{
		Name:   "users",
		Before: phase("before"),
		Steps:  []populate.Step{recorder(&log, "first"), recorder(&log, "second")},
		After:  phase("after"),
	})

	client.Command("populate:seed").
		AssertSuccessful().
		AssertErrorOutputContains("first  DONE").
		AssertErrorOutputContains("second  DONE").
		AssertErrorOutputContains("Database seeded.")

	if want := []string{"before", "first", "second", "after"}; !slices.Equal(log, want) {
		t.Errorf("order = %v, want %v", log, want)
	}
}

func TestRunsEverySeederInOrderWithoutArgument(t *testing.T) {
	var log []string
	client := newApp(t,
		populate.Seeder{Name: "a", Steps: []populate.Step{recorder(&log, "a1")}},
		populate.Seeder{Name: "b", Steps: []populate.Step{recorder(&log, "b1")}},
	)

	client.Command("populate:seed").AssertSuccessful()

	if want := []string{"a1", "b1"}; !slices.Equal(log, want) {
		t.Errorf("order = %v, want %v", log, want)
	}
}

func TestRunsOnlyTheNamedSeeder(t *testing.T) {
	var log []string
	client := newApp(t,
		populate.Seeder{Name: "a", Steps: []populate.Step{recorder(&log, "a1")}},
		populate.Seeder{Name: "b", Steps: []populate.Step{recorder(&log, "b1")}},
	)

	client.Command("populate:seed b").AssertSuccessful()

	if want := []string{"b1"}; !slices.Equal(log, want) {
		t.Errorf("ran %v, want %v", log, want)
	}
}

func TestUnknownSeederFailsWithTheKnownNames(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "a", Steps: []populate.Step{step("one")}})

	result := client.Command("populate:seed nope").AssertFailed()

	if !errors.Is(result.Err, populate.ErrUnknownSeeder) {
		t.Errorf("error = %v, want ErrUnknownSeeder", result.Err)
	}
	result.AssertErrorOutputContains(`the seeders are "a"`)
}

func TestNoSeedersRegistered(t *testing.T) {
	client := newApp(t)

	client.Command("populate:seed").AssertSuccessful().AssertErrorOutputContains("No seeders found.")
	client.Command("populate:seed x").AssertFailed().AssertErrorOutputContains("pass seeders to populate.New")
}

func TestStepFailureRollsBackOnlyThatStep(t *testing.T) {
	boom := errors.New("boom")
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{
		step("kept"),
		{Name: "broken", Run: func(ctx context.Context) error {
			if err := insert(ctx, "lost"); err != nil {
				return err
			}

			return boom
		}},
		step("never"),
	}})

	result := client.Command("populate:seed").AssertFailed()

	if !errors.Is(result.Err, boom) {
		t.Errorf("error = %v, want boom", result.Err)
	}
	result.AssertErrorOutputContains("kept  DONE").AssertErrorOutputContains("broken  ERROR").AssertErrorOutputMissing("never")
	client.AssertDatabaseHas("things", db.Values{"name": "kept"}).
		AssertDatabaseMissing("things", db.Values{"name": "lost"}).
		AssertDatabaseMissing("things", db.Values{"name": "never"})
}

func TestSkippedStepRollsBackItsWrites(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{
		{Name: "maybe", Run: func(ctx context.Context) error {
			if err := insert(ctx, "lost"); err != nil {
				return err
			}

			return populate.Skip("not today")
		}},
		step("after"),
	}})

	client.Command("populate:seed").
		AssertSuccessful().
		AssertErrorOutputContains("maybe  SKIPPED\n  not today").
		AssertErrorOutputContains("after  DONE")

	client.AssertDatabaseMissing("things", db.Values{"name": "lost"}).AssertDatabaseHas("things", db.Values{"name": "after"})
}

func TestSkippedStepWithoutReasonPrintsNoReason(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{
		{Name: "maybe", Run: func(context.Context) error { return populate.Skip("") }},
	}})

	result := client.Command("populate:seed").AssertSuccessful()

	result.AssertErrorOutputContains("maybe  SKIPPED\n").AssertErrorOutputMissing("SKIPPED\n  ")
}

func TestBeforeSkipSkipsTheWholeSeeder(t *testing.T) {
	var log []string
	client := newApp(t, populate.Seeder{
		Name:   "users",
		Before: func(context.Context) error { return populate.Skip("already seeded") },
		Steps:  []populate.Step{recorder(&log, "one")},
		After:  func(context.Context) error { log = append(log, "after"); return nil },
	})

	client.Command("populate:seed").AssertSuccessful().AssertErrorOutputContains("users  SKIPPED\n  already seeded")

	if len(log) != 0 {
		t.Errorf("ran %v, want nothing", log)
	}
}

func TestOnErrorSeesEveryFailingPhase(t *testing.T) {
	boom := errors.New("boom")
	fail := func(context.Context) error { return boom }
	phases := map[string]populate.Seeder{
		"before": {Name: "s", Before: fail, Steps: []populate.Step{step("one")}},
		"step":   {Name: "s", Steps: []populate.Step{{Name: "one", Run: fail}}},
		"after":  {Name: "s", Steps: []populate.Step{step("one")}, After: fail},
	}
	for phase, seeder := range phases {
		t.Run(phase, func(t *testing.T) {
			var seen error
			seeder.OnError = func(_ context.Context, err error) error {
				seen = err

				return nil
			}
			client := newApp(t, seeder)

			result := client.Command("populate:seed").AssertFailed()

			if seen != boom || !errors.Is(result.Err, boom) {
				t.Errorf("OnError saw %v and the command returned %v, want boom twice", seen, result.Err)
			}
		})
	}
}

func TestOnErrorReplacesTheError(t *testing.T) {
	replaced := errors.New("replaced")
	client := newApp(t, populate.Seeder{
		Name:    "users",
		Steps:   []populate.Step{{Name: "one", Run: func(context.Context) error { return errors.New("original") }}},
		OnError: func(context.Context, error) error { return replaced },
	})

	result := client.Command("populate:seed").AssertFailed()

	if !errors.Is(result.Err, replaced) {
		t.Errorf("error = %v, want the replacement", result.Err)
	}
}

func TestProductionAsksBeforeSeeding(t *testing.T) {
	var log []string
	seeder := populate.Seeder{Name: "users", Steps: []populate.Step{recorder(&log, "one")}}
	client := newAppEnv(t, map[string]string{"APP_ENV": "production"}, seeder)
	question := "Are you sure you want to run this command?"

	client.Command("populate:seed", laraveltest.Answer(question, "no")).AssertFailed().AssertErrorOutputContains("Command cancelled.")
	if len(log) != 0 {
		t.Fatalf("ran %v after the answer no", log)
	}

	client.Command("populate:seed", laraveltest.Answer(question, "yes")).AssertSuccessful()
	client.Command("populate:seed --force").AssertSuccessful()
	if len(log) != 2 {
		t.Errorf("ran %v, want twice (answer yes, and --force)", log)
	}
}

func TestDatabaseFlagNeedsAConnection(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{step("one")}})

	client.Command("populate:seed --database=nope").AssertFailed().AssertErrorOutputContains(`database connection "nope" isn't defined`)
}

func TestDatabaseFlagSeedsThatConnection(t *testing.T) {
	seeder := populate.Seeder{Name: "users", Steps: []populate.Step{{Name: "extras", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "extras", func(t *schema.Blueprint) { t.ID(); t.String("name").Nullable() }); err != nil {
			return err
		}

		return db.Table("extras").Insert(ctx, db.Values{"name": "x"})
	}}}}
	client := &app{base: t.TempDir()}
	client.Client = laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{populate.New(seeder)},
		Migrations: migrations,
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Database.Connections = map[string]config.Connection{"other": {URL: "sqlite::memory:"}}
		},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_BASE_PATH": client.base}), laraveltest.RefreshDatabase)

	client.Command("populate:seed --database=other").AssertSuccessful()

	if err := db.Table("extras").Insert(client.Context(), db.Values{"name": "x"}); err == nil {
		t.Error("the default connection has the table, want it only on the other connection")
	}
}
