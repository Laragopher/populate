package populate_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laragopher/populate"
)

// flaky returns a step that fails while *failing is true, and counts its runs.
func flaky(name string, failing *bool, runs *int) populate.Step {
	return populate.Step{Name: name, Run: func(ctx context.Context) error {
		*runs++
		if *failing {
			return errors.New("boom")
		}

		return insert(ctx, name)
	}}
}

// counted returns a step that inserts a row and counts its runs.
func counted(name string, runs *int) populate.Step {
	return populate.Step{Name: name, Run: func(ctx context.Context) error {
		*runs++

		return insert(ctx, name)
	}}
}

func TestContinueSkipsStepsThatAlreadyFinished(t *testing.T) {
	failing := true
	first, second := 0, 0
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{counted("first", &first), flaky("second", &failing, &second)}})

	client.Command("populate:seed").AssertFailed()
	if got := readFile(t, client.file("all.json")); got != `{"users":{"first":true}}` {
		t.Fatalf("continue file = %s", got)
	}

	failing = false
	client.Command("populate:seed --continue").
		AssertSuccessful().
		AssertErrorOutputContains("Continuing from previous incomplete seeding.").
		AssertErrorOutputContains("first  CONTINUE").
		AssertErrorOutputContains("second  DONE")

	if first != 1 || second != 2 {
		t.Errorf("runs = first %d, second %d, want 1 and 2", first, second)
	}
	if _, err := os.Stat(client.file("all.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the continue file survived a finished run: %v", err)
	}
}

func TestWithoutContinueEveryStepRunsAgain(t *testing.T) {
	failing := true
	first, second := 0, 0
	tally := populate.Step{Name: "first", Run: func(context.Context) error { first++; return nil }}
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{tally, flaky("second", &failing, &second)}})
	client.Command("populate:seed").AssertFailed()

	failing = false
	client.Command("populate:seed").AssertSuccessful().AssertErrorOutputContains("first  DONE")

	if first != 2 {
		t.Errorf("first ran %d times, want 2", first)
	}
}

func TestContinueFilePerTarget(t *testing.T) {
	failing := true
	runs := 0
	client := newApp(t, populate.Seeder{Name: "my seeder/x", Steps: []populate.Step{step("one"), flaky("two", &failing, &runs)}})

	client.Command("populate:seed 'my seeder/x'").AssertFailed()

	readFile(t, client.file("seeder-my_seeder_x.json"))
}

func TestContinueForcesTransactions(t *testing.T) {
	failing := true
	runs := 0
	seeder := populate.Seeder{Name: "users", NoTransactions: true, Steps: []populate.Step{step("one"), flaky("two", &failing, &runs)}}
	client := newApp(t, seeder)

	client.Command("populate:seed").AssertFailed()
	if _, err := os.Stat(client.file("all.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a run without transactions saved its progress: %v", err)
	}

	client.Command("populate:seed --continue").AssertFailed()
	readFile(t, client.file("all.json"))
}

func TestSkippedStepsRunAgainOnContinue(t *testing.T) {
	skipping := true
	runs := 0
	failing := true
	other := 0
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{
		{Name: "maybe", Run: func(ctx context.Context) error {
			runs++
			if skipping {
				return populate.Skip("")
			}

			return insert(ctx, "maybe")
		}},
		flaky("two", &failing, &other),
	}})
	client.Command("populate:seed").AssertFailed()

	skipping, failing = false, false
	client.Command("populate:seed --continue").AssertSuccessful().AssertErrorOutputContains("maybe  DONE")

	if runs != 2 {
		t.Errorf("the skipped step ran %d times, want 2", runs)
	}
}

func TestStepIDKeepsProgressAcrossRenames(t *testing.T) {
	failing := true
	runs, ran := 0, 0
	old := counted("old label", &ran)
	old.ID = "stable"
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{old, flaky("two", &failing, &runs)}})
	client.Command("populate:seed").AssertFailed()

	failing = false
	client.Command("populate:seed --continue").AssertSuccessful().AssertErrorOutputContains("old label  CONTINUE")
}

func TestContinueKeepsTheProgressOfAFailedResume(t *testing.T) {
	failing := true
	first, second, third := 0, 0, 0
	thirdFails := true
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{counted("first", &first), flaky("second", &failing, &second), flaky("third", &thirdFails, &third)}})
	client.Command("populate:seed").AssertFailed()

	failing = false
	client.Command("populate:seed --continue").AssertFailed()

	if got := readFile(t, client.file("all.json")); got != `{"users":{"first":true,"second":true}}` {
		t.Errorf("continue file = %s", got)
	}
}

func TestNestedSeederKeepsTheParentsProgress(t *testing.T) {
	child := populate.Seeder{Name: "child", Steps: []populate.Step{step("child one"), step("child two")}}
	failing := true
	parentRuns, last := 0, 0
	parent := populate.Seeder{Name: "parent", Steps: []populate.Step{
		counted("parent one", &parentRuns),
		{Name: "calls child", Run: func(ctx context.Context) error { return populate.Call(ctx, child) }},
		flaky("parent last", &failing, &last),
	}}
	client := newApp(t, parent)
	client.Command("populate:seed").AssertFailed()

	var saved map[string]map[string]bool
	if err := json.Unmarshal([]byte(readFile(t, client.file("all.json"))), &saved); err != nil {
		t.Fatal(err)
	}
	if !saved["parent"]["parent one"] || !saved["parent"]["calls child"] || !saved["child"]["child one"] || !saved["child"]["child two"] {
		t.Errorf("continue file = %v, want the parent's and the child's steps", saved)
	}

	failing = false
	client.Command("populate:seed --continue").AssertSuccessful().AssertErrorOutputContains("parent one  CONTINUE")
	if parentRuns != 1 {
		t.Errorf("the finished parent step ran %d times, want 1", parentRuns)
	}
}

func TestSameSeederCalledTwiceRunsTwice(t *testing.T) {
	runs := 0
	child := populate.Seeder{Name: "child", Steps: []populate.Step{{Name: "child step", Run: func(context.Context) error {
		runs++

		return nil
	}}}}
	parent := populate.Seeder{Name: "parent", Steps: []populate.Step{{Name: "twice", Run: func(ctx context.Context) error {
		if err := populate.Call(ctx, child); err != nil {
			return err
		}

		return populate.Call(ctx, child)
	}}}}
	client := newApp(t, parent)

	client.Command("populate:seed").AssertSuccessful()

	if runs != 2 {
		t.Errorf("the child ran %d times, want 2", runs)
	}
}

func TestInvalidSeederFailsCall(t *testing.T) {
	parent := populate.Seeder{Name: "parent", Steps: []populate.Step{{Name: "bad call", Run: func(ctx context.Context) error {
		return populate.Call(ctx, populate.Seeder{Name: "empty"})
	}}}}
	client := newApp(t, parent)

	result := client.Command("populate:seed").AssertFailed()

	if !errors.Is(result.Err, populate.ErrNoSteps) {
		t.Errorf("error = %v, want ErrNoSteps", result.Err)
	}
}

func TestUnreadableContinueFileFails(t *testing.T) {
	seeder := populate.Seeder{Name: "users", Steps: []populate.Step{step("one")}}

	t.Run("not json", func(t *testing.T) {
		client := newApp(t, seeder)
		write(t, client.file("all.json"), "not json")

		result := client.Command("populate:seed --continue").AssertFailed()

		if !errors.Is(result.Err, populate.ErrContinue) {
			t.Errorf("error = %v, want ErrContinue", result.Err)
		}
	})
	t.Run("a directory", func(t *testing.T) {
		client := newApp(t, seeder)
		if err := os.MkdirAll(client.file("all.json"), 0o755); err != nil {
			t.Fatal(err)
		}

		result := client.Command("populate:seed --continue").AssertFailed()

		if !errors.Is(result.Err, populate.ErrContinue) {
			t.Errorf("error = %v, want ErrContinue", result.Err)
		}
	})
	t.Run("missing is empty", func(t *testing.T) {
		client := newApp(t, seeder)

		client.Command("populate:seed --continue").AssertSuccessful().AssertErrorOutputMissing("Continuing")
	})
}

func TestProgressThatCannotBeSavedJoinsTheError(t *testing.T) {
	failing := true
	runs := 0
	seeder := populate.Seeder{Name: "users", Steps: []populate.Step{step("one"), flaky("two", &failing, &runs)}}

	tests := map[string]func(t *testing.T, client *app){
		"folder cannot be created": func(t *testing.T, client *app) {
			write(t, filepath.Join(client.base, "storage"), "a file, not a folder")
		},
		"folder is read only": func(t *testing.T, client *app) {
			if err := os.MkdirAll(filepath.Dir(client.file("all.json")), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(filepath.Dir(client.file("all.json")), 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(filepath.Dir(client.file("all.json")), 0o755) })
		},
		"file cannot be replaced": func(t *testing.T, client *app) {
			write(t, filepath.Join(client.file("all.json"), "blocker"), "x")
		},
	}
	for name, prepare := range tests {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, seeder)
			prepare(t, client)
			if os.Geteuid() == 0 && strings.Contains(name, "read only") {
				t.Skip("root ignores directory permissions")
			}

			result := client.Command("populate:seed").AssertFailed()

			if !strings.Contains(result.Err.Error(), "boom") || !strings.Contains(result.Err.Error(), "populate: writing continue file") {
				t.Errorf("error = %v, want boom joined with the write error", result.Err)
			}
		})
	}
}

func TestFinishedRunThatCannotRemoveTheFileFails(t *testing.T) {
	client := newApp(t, populate.Seeder{Name: "users", Steps: []populate.Step{step("one")}})
	write(t, filepath.Join(client.file("all.json"), "blocker"), "x")

	result := client.Command("populate:seed").AssertFailed()

	if !strings.Contains(result.Err.Error(), "populate: removing continue file") {
		t.Errorf("error = %v", result.Err)
	}
}

// write creates a file and its folders.
func write(t testing.TB, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}
