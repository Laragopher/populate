package populate_test

import (
	"errors"
	"testing"

	"github.com/laragopher/populate"
)

func TestSkipHasReason(t *testing.T) {
	err := populate.Skip("not today")

	skip, ok := errors.AsType[*populate.SkipError](err)
	if !ok || skip.Reason != "not today" {
		t.Fatalf("Skip() = %#v, want a SkipError with the reason", err)
	}
	if !errors.Is(err, populate.ErrSkip) {
		t.Error("the skip error does not match ErrSkip")
	}
	if got := err.Error(); got != "populate: skipped: not today" {
		t.Errorf("Error() = %q", got)
	}
}

func TestSkipWithoutReason(t *testing.T) {
	err := populate.Skip("")

	if skip, _ := errors.AsType[*populate.SkipError](err); skip.Reason != "" {
		t.Errorf("reason = %q, want empty", skip.Reason)
	}
	if got := err.Error(); got != "populate: skipped" {
		t.Errorf("Error() = %q", got)
	}
}

func TestErrorMessages(t *testing.T) {
	noSteps := &populate.NoStepsError{Seeder: "users"}
	if !errors.Is(noSteps, populate.ErrNoSteps) || noSteps.Error() != `populate: seeder "users" has no steps` {
		t.Errorf("NoStepsError = %q", noSteps)
	}

	unknown := &populate.UnknownSeederError{Name: "x", Known: []string{"a", "b"}}
	if !errors.Is(unknown, populate.ErrUnknownSeeder) || unknown.Error() != `populate: seeder "x" isn't defined; the seeders are "a", "b"` {
		t.Errorf("UnknownSeederError = %q", unknown)
	}

	none := &populate.UnknownSeederError{Name: "x"}
	if none.Error() != `populate: seeder "x" isn't defined; pass seeders to populate.New` {
		t.Errorf("UnknownSeederError without seeders = %q", none)
	}
}
