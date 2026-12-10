package populate_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/eventtest"
	"go.laravel.com/factory"

	"github.com/laragopher/populate"
)

// duplicateStep returns a step that inserts "partial", then violates the unique
// index once per attempt in attempts. It counts every attempt in runs.
func duplicateStep(runs *int, failing int, retry int) populate.Step {
	return populate.Step{Name: "dup", RetryUnique: retry, Run: func(ctx context.Context) error {
		*runs++
		if err := insert(ctx, "partial"); err != nil {
			return err
		}
		if *runs <= failing {
			return insert(ctx, "seed")
		}

		return nil
	}}
}

func TestRetryUniqueRunsAFreshAttempt(t *testing.T) {
	runs := 0
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{step("seed"), duplicateStep(&runs, 1, 0)}})

	client.Command("populate:seed").
		AssertSuccessful().
		AssertErrorOutputContains("dup  RETRY UNIQUE").
		AssertErrorOutputContains("dup  DONE")

	// The first attempt wrote "partial" before it failed, and the retry wrote it
	// again: the rows of a failed attempt must be gone.
	if runs != 2 {
		t.Errorf("attempts = %d, want 2", runs)
	}
	client.AssertDatabaseCount("things", 2)
}

func TestRetryUniqueCounts(t *testing.T) {
	tests := map[string]struct {
		retry    int
		wantRuns int
	}{
		"default is one retry": {0, 2},
		"three retries":        {3, 4},
		"negative disables":    {-1, 1},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			runs := 0
			client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{step("seed"), duplicateStep(&runs, 100, test.retry)}})

			result := client.Command("populate:seed").AssertFailed().AssertErrorOutputContains("dup  ERROR")

			if runs != test.wantRuns {
				t.Errorf("attempts = %d, want %d", runs, test.wantRuns)
			}
			if got := strings.Count(result.Stderr, "RETRY UNIQUE"); got != test.wantRuns-1 {
				t.Errorf("RETRY UNIQUE lines = %d, want %d", got, test.wantRuns-1)
			}
		})
	}
}

func TestNoTransactionsMeansNoRetry(t *testing.T) {
	runs := 0
	client := newApp(t, populate.Seeder{Name: "users", NoTransactions: true, Steps: []populate.Step{step("seed"), duplicateStep(&runs, 100, 0)}})

	client.Command("populate:seed").AssertFailed().AssertErrorOutputMissing("RETRY UNIQUE")

	if runs != 1 {
		t.Errorf("attempts = %d, want 1", runs)
	}
}

func TestNoTransactionsKeepsTheRowsOfAFailedStep(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", NoTransactions: true, Steps: []populate.Step{
		{Name: "broken", Run: func(ctx context.Context) error {
			if err := insert(ctx, "kept"); err != nil {
				return err
			}

			return populate.Skip("")
		}},
	}})

	client.Command("populate:seed").AssertSuccessful()

	client.AssertDatabaseHas("things", db.Values{"name": "kept"})
}

type announced struct{}

func TestEventModes(t *testing.T) {
	dispatch := func(name string, mode populate.Events) populate.Step {
		return populate.Step{Name: name, Events: mode, Run: func(ctx context.Context) error { return event.Dispatch(ctx, announced{}) }}
	}
	tests := map[string]struct {
		withoutEvents bool
		mode          populate.Events
		want          int
	}{
		"inherit, seeder fires":  {false, populate.EventsInherit, 1},
		"inherit, seeder mutes":  {true, populate.EventsInherit, 0},
		"mute overrides":         {false, populate.EventsMute, 0},
		"fire overrides":         {true, populate.EventsFire, 1},
		"fire when seeder fires": {false, populate.EventsFire, 1},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, populate.Seeder{Name: "users", WithoutEvents: test.withoutEvents, Steps: []populate.Step{dispatch("announce", test.mode)}})
			fake := eventtest.New(client)

			client.Command("populate:seed").AssertSuccessful()

			fake.AssertDispatchedTimes[announced](test.want)
		})
	}
}

type thing struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

var things = factory.New(func(fake *factory.Faker) thing { return thing{Name: fake.Unique().Email()} })

func TestCountsAreReported(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{
		{Name: "created", Run: func(ctx context.Context) error { return populate.Create(ctx, things, 3) }},
		{Name: "inserted", Run: func(ctx context.Context) error { return populate.Insert(ctx, things, 2) }},
		{Name: "counted", Run: func(ctx context.Context) error {
			populate.Count(ctx, 0)

			return nil
		}},
		{Name: "plain", Run: func(context.Context) error { return nil }},
	}})

	client.Command("populate:seed").
		AssertSuccessful().
		AssertErrorOutputContains("created  (3) DONE").
		AssertErrorOutputContains("inserted  (2) DONE").
		AssertErrorOutputContains("counted  (0) DONE").
		AssertErrorOutputContains("plain  DONE\n")

	client.AssertDatabaseCount("things", 5)
}

func TestFactoryErrorsFailTheStep(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{
		{Name: "created", Run: func(ctx context.Context) error {
			// The same unique email twice cannot be created.
			return populate.Create(ctx, things, 2, func(m *thing) { m.Name = "same" })
		}},
	}})

	client.Command("populate:seed").AssertFailed().AssertErrorOutputContains("created  ERROR")
}

func TestInsertErrorFailsTheStep(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{
		{Name: "inserted", Run: func(ctx context.Context) error {
			return populate.Insert(ctx, things, 2, func(m *thing) { m.Name = "same" })
		}},
	}})

	client.Command("populate:seed").AssertFailed().AssertErrorOutputContains("inserted  ERROR")
}

func TestCountOutsideAStepDoesNothing(t *testing.T) {
	populate.Count(context.Background(), 5)
}
